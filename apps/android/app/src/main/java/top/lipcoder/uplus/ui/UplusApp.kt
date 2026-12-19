package top.lipcoder.uplus.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import kotlinx.coroutines.delay
import top.lipcoder.uplus.data.Account

/**
 * 应用入口：负责轮询、登录态切换、Snackbar 与把 ViewModel 的动作接到界面上。
 * 每个客户端只显示登录后自己的那个 U+ 账号，所以界面没有账号列表。
 */
@Composable
fun UplusApp(viewModel: UplusViewModel = viewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current

    // 前台每秒刷新一次；退到后台自动停下，省电也省流量。
    LaunchedEffect(lifecycleOwner) {
        lifecycleOwner.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            while (true) {
                viewModel.refresh()
                delay(1_000)
            }
        }
    }

    val snackbarHostState = remember { SnackbarHostState() }
    LaunchedEffect(state.toast) {
        val message = state.toast ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(message)
        viewModel.consumeToast()
    }

    Box(Modifier.fillMaxSize()) {
        when {
            !state.loaded -> LoadingState()
            state.account == null -> {
                if (state.online) {
                    LoginScreen(
                        loggingIn = state.loggingIn,
                        sendingCaptcha = state.sendingCaptcha,
                        serverLabel = state.serverLabel,
                        onSendCaptcha = viewModel::sendCaptcha,
                        onPasswordLogin = viewModel::loginWithPassword,
                        onCaptchaLogin = viewModel::loginWithCaptcha,
                    )
                } else {
                    OfflineState(message = state.banner, onRetry = viewModel::refresh)
                }
            }
            else -> AccountHome(
                state = state,
                onRefresh = viewModel::refresh,
                onToggleSignIn = viewModel::setSignInEnabled,
                onToggleHomework = viewModel::setHomeworkEnabled,
                onSaveSeconds = viewModel::setSignInSeconds,
                onLogout = viewModel::logout,
            )
        }
        SnackbarHost(
            hostState = snackbarHostState,
            modifier = Modifier.align(Alignment.BottomCenter),
        )
    }
}

@Composable
private fun AccountHome(
    state: UplusViewModel.UiState,
    onRefresh: () -> Unit,
    onToggleSignIn: (Boolean) -> Unit,
    onToggleHomework: (Boolean) -> Unit,
    onSaveSeconds: (Int) -> Unit,
    onLogout: () -> Unit,
) {
    val account = state.account ?: return
    var tab by rememberSaveable { mutableIntStateOf(0) }

    Column(Modifier.fillMaxSize()) {
        UplusTopBar(state = state, onRefresh = onRefresh)
        state.banner?.let { message ->
            ConnectionBanner(message = message, onRetry = onRefresh)
        }
        TabRow(
            selectedTabIndex = tab,
            containerColor = MaterialTheme.colorScheme.surface,
        ) {
            Tab(
                selected = tab == 0,
                onClick = { tab = 0 },
                text = { Text("账号") },
            )
            Tab(
                selected = tab == 1,
                onClick = { tab = 1 },
                text = { Text("实验报告") },
            )
        }
        when (tab) {
            0 -> AccountTab(
                state = state,
                account = account,
                onToggleSignIn = onToggleSignIn,
                onToggleHomework = onToggleHomework,
                onSaveSeconds = onSaveSeconds,
                onLogout = onLogout,
            )
            else -> ExperimentsScreen(accountKey = account.maskedPhone)
        }
    }
}

@Composable
private fun AccountTab(
    state: UplusViewModel.UiState,
    account: Account,
    onToggleSignIn: (Boolean) -> Unit,
    onToggleHomework: (Boolean) -> Unit,
    onSaveSeconds: (Int) -> Unit,
    onLogout: () -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, top = 14.dp, end = 16.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            AccountCard(
                account = account,
                busy = state.busy,
                onToggleSignIn = onToggleSignIn,
                onToggleHomework = onToggleHomework,
                onSaveSeconds = onSaveSeconds,
                onLogout = onLogout,
            )
        }
        if (account.homeworkEnabled && account.homework.courses.isNotEmpty()) {
            item { CourseHomeworkPanel(account.homework.courses) }
        }
        item { Footnote(account = account, serverLabel = state.serverLabel) }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun UplusTopBar(
    state: UplusViewModel.UiState,
    onRefresh: () -> Unit,
) {
    val statusText = when {
        !state.loaded -> "● 正在连接"
        state.online -> "● 自动更新 · ${state.lastUpdated}"
        else -> "● 连接中断 · 正在重试"
    }
    val statusColor = when {
        !state.loaded -> MaterialTheme.colorScheme.onSurfaceVariant
        state.online -> MaterialTheme.colorScheme.primary
        else -> MaterialTheme.colorScheme.error
    }

    Column {
        TopAppBar(
            title = {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "UPLUS",
                        fontSize = 20.sp,
                        fontWeight = FontWeight.ExtraBold,
                        letterSpacing = 2.sp,
                    )
                    Spacer(Modifier.width(10.dp))
                    Text(text = statusText, fontSize = 11.sp, color = statusColor)
                }
            },
            actions = {
                TextButton(onClick = onRefresh) { Text("刷新", fontSize = 13.sp) }
            },
            colors = TopAppBarDefaults.topAppBarColors(
                containerColor = MaterialTheme.colorScheme.surface,
                titleContentColor = MaterialTheme.colorScheme.onSurface,
            ),
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    }
}

@Composable
private fun ConnectionBanner(message: String, onRetry: () -> Unit) {
    Surface(
        color = MaterialTheme.colorScheme.errorContainer,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            modifier = Modifier.padding(start = 16.dp, end = 8.dp, top = 10.dp, bottom = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = message,
                modifier = Modifier.weight(1f),
                fontSize = 12.sp,
                lineHeight = 18.sp,
                color = MaterialTheme.colorScheme.onErrorContainer,
            )
            Spacer(Modifier.width(8.dp))
            TextButton(onClick = onRetry) { Text("重试", fontSize = 13.sp) }
        }
    }
}

@Composable
private fun LoadingState() {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            CircularProgressIndicator(
                modifier = Modifier.size(28.dp),
                strokeWidth = 3.dp,
                color = MaterialTheme.colorScheme.primary,
            )
            Spacer(Modifier.size(14.dp))
            Text("正在连接服务端…", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun OfflineState(message: String?, onRetry: () -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp),
            modifier = Modifier.padding(32.dp),
        ) {
            Text(
                text = "连不上服务端",
                fontSize = 17.sp,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            message?.let {
                Text(
                    text = it,
                    fontSize = 12.sp,
                    lineHeight = 18.sp,
                    textAlign = TextAlign.Center,
                    color = MaterialTheme.colorScheme.error,
                )
            }
            Text(
                text = "请检查手机网络，以及服务端是否在运行。\n服务端地址写死在构建配置里，改地址需要重新打包。",
                fontSize = 13.sp,
                lineHeight = 20.sp,
                textAlign = TextAlign.Center,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.size(4.dp))
            Button(onClick = onRetry) { Text("重试") }
        }
    }
}

@Composable
private fun Footnote(account: Account, serverLabel: String) {
    Column(
        modifier = Modifier.padding(top = 4.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            text = "签到时间：本次签到剩余多少秒时自动签到，例如 10 表示结束前 10 秒。",
            fontSize = 11.sp,
            lineHeight = 16.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = "自动作业：服务端定时检查待作答作业并调用 AI 提交，需要在服务端配置 UPLUS_AI_TOKEN。",
            fontSize = 11.sp,
            lineHeight = 16.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (!account.signInEnabled && !account.homeworkEnabled) {
            Text(
                text = "打开开关后，服务端会立即开始后台任务；退出登录只会清除本机凭证，不会删除服务端账号。",
                fontSize = 11.sp,
                lineHeight = 16.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Text(
            text = "服务端：$serverLabel",
            fontSize = 11.sp,
            lineHeight = 16.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
        )
    }
}
