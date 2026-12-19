package top.lipcoder.uplus.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import top.lipcoder.uplus.data.Account
import top.lipcoder.uplus.data.CourseHomework
import top.lipcoder.uplus.data.SignInStatus
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val lastTimeFormatter: DateTimeFormatter = DateTimeFormatter.ofPattern("MM-dd HH:mm")

/**
 * 当前登录账号的卡片：签到状态与签到码放在最上面（最需要一眼看到），
 * 开关和签到时间在下半部分，退出登录收在右上角。
 */
@Composable
fun AccountCard(
    account: Account,
    busy: Boolean,
    onToggleSignIn: (Boolean) -> Unit,
    onToggleHomework: (Boolean) -> Unit,
    onSaveSeconds: (Int) -> Unit,
    onLogout: () -> Unit,
) {
    var secondsText by rememberSaveable(account.maskedPhone) { mutableStateOf(account.time.toString()) }
    var secondsFocused by remember { mutableStateOf(false) }
    var confirmLogout by remember { mutableStateOf(false) }

    val focusManager = LocalFocusManager.current
    val bringIntoView = remember { BringIntoViewRequester() }

    // 等键盘弹出、窗口尺寸稳定后再滚动，否则计算的是键盘出现前的位置。
    LaunchedEffect(secondsFocused) {
        if (secondsFocused) {
            delay(320)
            runCatching { bringIntoView.bringIntoView() }
        }
    }

    // 服务端时间变了就同步输入框，但用户正在输入时不打断。
    LaunchedEffect(account.time) {
        if (!secondsFocused) secondsText = account.time.toString()
    }

    val secondsValue = secondsText.toIntOrNull()
    val secondsValid = secondsValue != null && secondsValue in 1..86_400

    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        elevation = CardDefaults.cardElevation(defaultElevation = 0.dp),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 抬头：脱敏手机号 + 忙碌指示 + 退出登录
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(
                        text = account.maskedPhone,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.Bold,
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                    Text(
                        text = "仅自己可见的 U+ 账号",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (busy) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(13.dp),
                        strokeWidth = 2.dp,
                        color = MaterialTheme.colorScheme.primary,
                    )
                    Spacer(Modifier.width(6.dp))
                }
                TextButton(
                    onClick = { confirmLogout = true },
                    enabled = !busy,
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 0.dp),
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("退出登录", fontSize = 13.sp)
                }
            }

            // 状态区：先签到码，再作业
            SignInSection(signIn = account.signIn, enabled = account.signInEnabled)
            StatusRow(
                label = "作业",
                text = account.homework.status,
                active = account.homeworkEnabled,
            )

            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

            // 控制区
            ToggleRow(
                label = "自动签到",
                checked = account.signInEnabled,
                enabled = !busy,
                onCheckedChange = onToggleSignIn,
            )
            ToggleRow(
                label = "自动作业",
                checked = account.homeworkEnabled,
                enabled = !busy,
                onCheckedChange = onToggleHomework,
            )

            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("签到时间", fontSize = 14.sp, color = MaterialTheme.colorScheme.onSurface)
                    Text(
                        text = "本次签到剩余多少秒时执行",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                OutlinedTextField(
                    value = secondsText,
                    onValueChange = { input -> secondsText = input.filter { it.isDigit() }.take(5) },
                    modifier = Modifier
                        .width(84.dp)
                        .bringIntoViewRequester(bringIntoView)
                        .onFocusChanged { state -> secondsFocused = state.isFocused },
                    singleLine = true,
                    enabled = !busy,
                    isError = secondsText.isNotEmpty() && !secondsValid,
                    keyboardOptions = KeyboardOptions(
                        keyboardType = KeyboardType.Number,
                        imeAction = ImeAction.Done,
                    ),
                    // 键盘上的“完成”直接保存，省得去找被挡住的按钮。
                    keyboardActions = KeyboardActions(
                        onDone = {
                            if (secondsValid) secondsValue?.let(onSaveSeconds)
                            focusManager.clearFocus()
                        },
                    ),
                    textStyle = LocalTextStyle.current.copy(
                        textAlign = TextAlign.Center,
                        fontSize = 15.sp,
                    ),
                )
                Spacer(Modifier.width(8.dp))
                TextButton(
                    onClick = {
                        secondsValue?.let(onSaveSeconds)
                        focusManager.clearFocus()
                    },
                    enabled = !busy && secondsValid && secondsValue != account.time,
                ) {
                    Text("保存", fontSize = 13.sp)
                }
            }

            Text(
                text = "最近签到：${formatLastTime(account.lastTime) ?: "—"}",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }

    if (confirmLogout) {
        AlertDialog(
            onDismissRequest = { confirmLogout = false },
            title = { Text("退出登录") },
            text = {
                Text("退出后这台设备会清除登录凭证，不再显示 ${account.maskedPhone} 的数据；服务端保存的账号与后台任务不受影响。下次使用需要重新登录。")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmLogout = false
                        onLogout()
                    },
                    colors = ButtonDefaults.textButtonColors(contentColor = MaterialTheme.colorScheme.error),
                ) {
                    Text("退出登录")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmLogout = false }) { Text("取消") }
            },
        )
    }
}

/**
 * 课程作业列表：每门课程是否有作业、有待答或已截止时是什么情况。
 * 数据来自账号的 homework.courses，只统计当前唯一账号、且仅在开启自动作业后才有内容。
 */
@Composable
fun CourseHomeworkPanel(courses: List<CourseHomework>) {
    if (courses.isEmpty()) return
    val withHomework = courses.count { it.hasHomework }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                text = "课程作业",
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = "$withHomework 门有作业 / 共 ${courses.size} 门",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            courses.forEach { course -> CourseHomeworkRow(course) }
        }
    }
}

@Composable
private fun CourseHomeworkRow(course: CourseHomework) {
    val (background, foreground) = when {
        course.error.isNotBlank() -> Color(0xFFFFF0EB) to Color(0xFFA33F29)
        !course.hasHomework -> MaterialTheme.colorScheme.surfaceVariant to MaterialTheme.colorScheme.onSurfaceVariant
        course.pending > 0 || course.pendingSubmit > 0 || course.expired > 0 || course.skipped > 0 ->
            Color(0xFFFFF2E2) to Color(0xFF9A5B16)
        else -> MaterialTheme.colorScheme.primaryContainer to MaterialTheme.colorScheme.onPrimaryContainer
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                text = course.name.ifBlank { "未命名课程" },
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.onSurface,
            )
            if (course.warning.isNotBlank()) {
                Text(
                    text = course.warning,
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Spacer(Modifier.width(8.dp))
        Surface(color = background, shape = RoundedCornerShape(8.dp)) {
            Text(
                text = course.label.ifBlank { course.error.ifBlank { "—" } },
                modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
                fontSize = 11.sp,
                color = foreground,
            )
        }
    }
}

@Composable
private fun SignInSection(signIn: SignInStatus, enabled: Boolean) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        StatusRow(label = "签到", text = signIn.status, active = enabled)

        signIn.remainingSeconds?.let { remaining ->
            Text(
                text = "本次签到剩余 $remaining 秒",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        val code = signIn.signInCode?.takeIf { it.isNotBlank() }
        if (code != null) {
            Surface(
                color = MaterialTheme.colorScheme.primaryContainer,
                shape = RoundedCornerShape(10.dp),
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "签到码",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                    Spacer(Modifier.width(10.dp))
                    Text(
                        text = code,
                        fontSize = 20.sp,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = 2.sp,
                        color = MaterialTheme.colorScheme.onPrimaryContainer,
                    )
                }
            }
        }
    }
}

@Composable
private fun StatusRow(label: String, text: String, active: Boolean) {
    Row(verticalAlignment = Alignment.Top) {
        Text(
            text = label,
            modifier = Modifier.width(36.dp),
            fontSize = 13.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Surface(
            color = if (active) {
                MaterialTheme.colorScheme.primaryContainer
            } else {
                MaterialTheme.colorScheme.surfaceVariant
            },
            shape = RoundedCornerShape(8.dp),
            modifier = Modifier.weight(1f),
        ) {
            Text(
                text = text.ifBlank { "—" },
                modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                fontSize = 12.sp,
                lineHeight = 17.sp,
                color = if (active) {
                    MaterialTheme.colorScheme.onPrimaryContainer
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant
                },
            )
        }
    }
}

@Composable
private fun ToggleRow(
    label: String,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = label,
            modifier = Modifier.weight(1f),
            fontSize = 14.sp,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Switch(
            checked = checked,
            onCheckedChange = onCheckedChange,
            enabled = enabled,
            colors = SwitchDefaults.colors(
                checkedThumbColor = Color.White,
                checkedTrackColor = MaterialTheme.colorScheme.primary,
                uncheckedThumbColor = Color.White,
                uncheckedTrackColor = MaterialTheme.colorScheme.outline,
                uncheckedBorderColor = MaterialTheme.colorScheme.outline,
            ),
        )
    }
}

/** RFC3339 时间转成本地“月-日 时:分”，解析失败时原样显示。 */
private fun formatLastTime(raw: String?): String? {
    if (raw.isNullOrBlank()) return null
    return runCatching {
        OffsetDateTime.parse(raw)
            .atZoneSameInstant(ZoneId.systemDefault())
            .format(lastTimeFormatter)
    }.getOrNull() ?: raw
}
