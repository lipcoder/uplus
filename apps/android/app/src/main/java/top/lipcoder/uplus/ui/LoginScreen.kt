package top.lipcoder.uplus.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Tab
import androidx.compose.material3.TabRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay

/**
 * 首次使用（服务端还没有账号）时的登录页。
 * 支持密码登录和短信验证码登录；登录成功后由 UplusViewModel 切换为账号主页。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LoginScreen(
    loggingIn: Boolean,
    sendingCaptcha: Boolean,
    serverLabel: String,
    onSendCaptcha: (String, (String?) -> Unit) -> Unit,
    onPasswordLogin: (String, String, (String?) -> Unit) -> Unit,
    onCaptchaLogin: (String, String, (String?) -> Unit) -> Unit,
) {
    var mode by rememberSaveable { mutableIntStateOf(0) } // 0 = 密码登录，1 = 验证码登录
    var phone by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var captcha by rememberSaveable { mutableStateOf("") }
    var error by rememberSaveable { mutableStateOf<String?>(null) }
    var countdown by rememberSaveable { mutableIntStateOf(0) }
    var passwordVisible by rememberSaveable { mutableStateOf(false) }

    // 验证码倒计时：每秒减 1，到 0 后可以重新发送。
    LaunchedEffect(countdown) {
        if (countdown > 0) {
            delay(1_000)
            countdown -= 1
        }
    }

    val focusManager = LocalFocusManager.current
    val phoneValid = phone.length == 11
    val canSubmit = !loggingIn && phoneValid && when (mode) {
        0 -> password.isNotEmpty()
        else -> captcha.isNotEmpty()
    }

    val submit: () -> Unit = {
        if (canSubmit) {
            error = null
            if (mode == 0) {
                onPasswordLogin(phone, password) { message -> error = message }
            } else {
                onCaptchaLogin(phone, captcha) { message -> error = message }
            }
        }
    }

    Surface(
        color = MaterialTheme.colorScheme.background,
        modifier = Modifier.fillMaxSize(),
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .imePadding()
                .padding(horizontal = 22.dp, vertical = 28.dp),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = "UPLUS",
                fontSize = 34.sp,
                fontWeight = FontWeight.ExtraBold,
                letterSpacing = 4.sp,
                color = MaterialTheme.colorScheme.onBackground,
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = "登录你的 U+ 账号",
                fontSize = 15.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                text = "登录后这里只显示你自己的 U+ 账号。\n服务端可以服务多个账号，彼此看不到对方的数据。",
                fontSize = 12.sp,
                lineHeight = 19.sp,
                textAlign = TextAlign.Center,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(22.dp))

            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(20.dp),
                color = MaterialTheme.colorScheme.surface,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    TabRow(selectedTabIndex = mode, containerColor = MaterialTheme.colorScheme.surface) {
                        Tab(
                            selected = mode == 0,
                            onClick = {
                                mode = 0
                                error = null
                            },
                            text = { Text("密码登录") },
                        )
                        Tab(
                            selected = mode == 1,
                            onClick = {
                                mode = 1
                                error = null
                            },
                            text = { Text("验证码登录") },
                        )
                    }

                    OutlinedTextField(
                        value = phone,
                        onValueChange = {
                            phone = it.filter { ch -> ch.isDigit() }.take(11)
                            error = null
                        },
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("手机号") },
                        singleLine = true,
                        enabled = !loggingIn,
                        keyboardOptions = KeyboardOptions(
                            keyboardType = KeyboardType.Phone,
                            imeAction = ImeAction.Next,
                        ),
                        keyboardActions = KeyboardActions(
                            onNext = { focusManager.moveFocus(FocusDirection.Down) },
                        ),
                    )

                    if (mode == 0) {
                        OutlinedTextField(
                            value = password,
                            onValueChange = {
                                password = it
                                error = null
                            },
                            modifier = Modifier.fillMaxWidth(),
                            label = { Text("密码") },
                            singleLine = true,
                            enabled = !loggingIn,
                            visualTransformation = if (passwordVisible) {
                                VisualTransformation.None
                            } else {
                                PasswordVisualTransformation()
                            },
                            keyboardOptions = KeyboardOptions(
                                keyboardType = KeyboardType.Password,
                                imeAction = ImeAction.Done,
                            ),
                            keyboardActions = KeyboardActions(onDone = { submit() }),
                            trailingIcon = {
                                TextButton(onClick = { passwordVisible = !passwordVisible }) {
                                    Text(if (passwordVisible) "隐藏" else "显示", fontSize = 12.sp)
                                }
                            },
                        )
                    } else {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            OutlinedTextField(
                                value = captcha,
                                onValueChange = {
                                    captcha = it.filter { ch -> ch.isDigit() }.take(6)
                                    error = null
                                },
                                modifier = Modifier.weight(1f),
                                label = { Text("短信验证码") },
                                singleLine = true,
                                enabled = !loggingIn,
                                keyboardOptions = KeyboardOptions(
                                    keyboardType = KeyboardType.Number,
                                    imeAction = ImeAction.Done,
                                ),
                                keyboardActions = KeyboardActions(onDone = { submit() }),
                            )
                            Spacer(Modifier.width(8.dp))
                            OutlinedButton(
                                onClick = {
                                    if (!sendingCaptcha && countdown == 0) {
                                        if (!phoneValid) {
                                            error = "请先填写 11 位手机号"
                                        } else {
                                            error = null
                                            onSendCaptcha(phone) { message ->
                                                if (message == null) {
                                                    countdown = 60
                                                } else {
                                                    error = message
                                                }
                                            }
                                        }
                                    }
                                },
                                enabled = !sendingCaptcha && countdown == 0 && !loggingIn,
                            ) {
                                Text(
                                    text = when {
                                        countdown > 0 -> "${countdown}s 后重发"
                                        sendingCaptcha -> "发送中…"
                                        else -> "发送验证码"
                                    },
                                    fontSize = 12.sp,
                                )
                            }
                        }
                    }

                    error?.let { message ->
                        Text(
                            text = message,
                            fontSize = 12.sp,
                            lineHeight = 18.sp,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }

                    Button(
                        onClick = submit,
                        enabled = canSubmit,
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        if (loggingIn) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(14.dp),
                                strokeWidth = 2.dp,
                                color = MaterialTheme.colorScheme.onPrimary,
                            )
                            Spacer(Modifier.width(8.dp))
                        }
                        Text(if (loggingIn) "正在登录…" else "登录", fontSize = 14.sp)
                    }
                }
            }

            Spacer(Modifier.height(18.dp))
            Text(
                text = "密码登录会保存密码，登录失效后服务端可以自动重新认证；验证码登录不会保存密码。",
                fontSize = 11.sp,
                lineHeight = 17.sp,
                textAlign = TextAlign.Center,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(6.dp))
            Text(
                text = "服务端：$serverLabel",
                fontSize = 11.sp,
                textAlign = TextAlign.Center,
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
            )
        }
    }
}
