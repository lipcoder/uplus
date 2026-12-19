package top.lipcoder.uplus.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import top.lipcoder.uplus.data.Account
import top.lipcoder.uplus.data.ApiException
import top.lipcoder.uplus.data.LoginResponse
import top.lipcoder.uplus.data.ServerConfig
import top.lipcoder.uplus.data.TokenStore
import top.lipcoder.uplus.data.UplusApi
import top.lipcoder.uplus.data.UplusSession
import java.time.LocalTime
import java.time.format.DateTimeFormatter

/**
 * 持有“自己的”账号状态与界面动作。服务端可以服务多个账号，但这个客户端只使用
 * 登录后拿到的 token，因此只能看到和修改 token 对应的那一个账号。
 *
 * 前台每秒拉一次 GET /api/v1/account（带上 ETag，没变化时服务端返回 304）；
 * 登录、开关、签到时间、退出登录成功后立即更新界面，失败则回滚到操作前的快照。
 */
class UplusViewModel(application: Application) : AndroidViewModel(application) {

    data class UiState(
        /** 当前登录的账号；null 表示还没有登录。 */
        val account: Account? = null,
        /** 是否已经完成过一次请求（首次进入时显示“正在连接”）。 */
        val loaded: Boolean = false,
        val online: Boolean = true,
        val lastUpdated: String = "",
        /** 顶部常驻错误横幅：连接失败、被 Cloudflare 拦截等。 */
        val banner: String? = null,
        /** 一次性提示，交给 Snackbar 展示后清空。 */
        val toast: String? = null,
        /** 正在修改开关 / 签到时间 / 退出登录。 */
        val busy: Boolean = false,
        val loggingIn: Boolean = false,
        val sendingCaptcha: Boolean = false,
        val serverLabel: String = ServerConfig.baseUrl,
    )

    private val _state = MutableStateFlow(UiState())
    val state: StateFlow<UiState> = _state.asStateFlow()

    private val tokenStore = TokenStore(application)
    private val api = UplusApi()
    private val refreshMutex = Mutex()
    private val clock = DateTimeFormatter.ofPattern("HH:mm:ss")
    private var accountEtag: String? = null

    init {
        // 进程启动时把上次保存的会话 token 放回内存，之后所有请求都带上它。
        UplusSession.token = tokenStore.load()
    }

    /** 拉取一次自己的账号；同一时刻只允许一个请求在跑，避免每秒轮询堆积。 */
    fun refresh() {
        // 还没有 token：直接显示登录页，不用去请求服务端。
        if (UplusSession.token == null) {
            if (!_state.value.loaded) _state.update { it.copy(loaded = true) }
            return
        }
        viewModelScope.launch {
            if (!refreshMutex.tryLock()) return@launch
            try {
                val snapshot = api.account(accountEtag)
                val now = LocalTime.now().format(clock)
                if (snapshot.notModified) {
                    // 304：账号状态没变，沿用本地数据，不传正文。
                    _state.update {
                        it.copy(loaded = true, online = true, banner = null, lastUpdated = now)
                    }
                } else {
                    accountEtag = snapshot.etag
                    _state.update {
                        it.copy(
                            account = snapshot.account,
                            loaded = true,
                            online = true,
                            banner = null,
                            lastUpdated = now,
                        )
                    }
                }
            } catch (e: ApiException) {
                if (e.statusCode == 401) {
                    // token 失效（或服务端换了签名密钥）：清掉本机凭证，回到登录页。
                    clearSession()
                    _state.update {
                        it.copy(
                            account = null,
                            loaded = true,
                            online = true,
                            banner = null,
                            toast = e.message ?: "登录已失效，请重新登录",
                        )
                    }
                } else {
                    _state.update { it.copy(loaded = true, online = false, banner = e.message) }
                }
            } finally {
                refreshMutex.unlock()
            }
        }
    }

    fun consumeToast() {
        _state.update { it.copy(toast = null) }
    }

    fun loginWithPassword(phone: String, password: String, onFinished: (String?) -> Unit) {
        login({ api.loginWithPassword(phone.trim(), password) }, onFinished)
    }

    fun loginWithCaptcha(phone: String, captcha: String, onFinished: (String?) -> Unit) {
        login({ api.loginWithCaptcha(phone.trim(), captcha.trim()) }, onFinished)
    }

    /**
     * 登录：服务端认证 U+ 账号并返回会话 token + 自己的账号视图。
     * 认证可能比较慢，所以用回调把结果带回登录页：返回 null 表示成功，否则是要显示的错误信息。
     */
    private fun login(block: suspend () -> LoginResponse, onFinished: (String?) -> Unit) {
        if (_state.value.loggingIn) return
        _state.update { it.copy(loggingIn = true) }
        viewModelScope.launch {
            var error: String? = null
            try {
                val response = block()
                val account = response.account
                    ?: throw ApiException("服务端没有返回账号信息", ApiException.Kind.OTHER)
                tokenStore.save(response.token)
                UplusSession.token = response.token
                accountEtag = null
                _state.update {
                    it.copy(
                        account = account,
                        loaded = true,
                        online = true,
                        banner = null,
                        toast = "登录成功",
                    )
                }
            } catch (e: ApiException) {
                error = e.message
            } finally {
                _state.update { it.copy(loggingIn = false) }
                onFinished(error)
            }
        }
    }

    fun sendCaptcha(phone: String, onFinished: (String?) -> Unit) {
        if (_state.value.sendingCaptcha) return
        _state.update { it.copy(sendingCaptcha = true) }
        viewModelScope.launch {
            var error: String? = null
            try {
                api.sendCaptcha(phone.trim())
            } catch (e: ApiException) {
                error = e.message
            } finally {
                _state.update { it.copy(sendingCaptcha = false) }
                onFinished(error)
            }
        }
    }

    fun setSignInEnabled(enabled: Boolean) =
        mutate({ it.copy(signInEnabled = enabled) }) { api.updateSettings(signInEnabled = enabled) }

    fun setHomeworkEnabled(enabled: Boolean) =
        mutate({ it.copy(homeworkEnabled = enabled) }) { api.updateSettings(homeworkEnabled = enabled) }

    fun setSignInSeconds(seconds: Int) =
        mutate({ it.copy(time = seconds) }) { api.updateSettings(time = seconds) }

    /** 先乐观更新本地状态，失败则整份回滚到操作前的账号快照。 */
    private fun mutate(
        optimistic: (Account) -> Account,
        block: suspend () -> Account,
    ) {
        if (_state.value.busy) return
        val snapshot = _state.value.account ?: return
        _state.update { it.copy(account = optimistic(snapshot), busy = true) }
        viewModelScope.launch {
            try {
                val account = block()
                _state.update { it.copy(account = account) }
            } catch (e: ApiException) {
                if (e.statusCode == 401) {
                    clearSession()
                    _state.update {
                        it.copy(
                            account = null,
                            loaded = true,
                            online = true,
                            banner = null,
                            toast = e.message ?: "登录已失效，请重新登录",
                        )
                    }
                } else {
                    _state.update { it.copy(account = snapshot, toast = e.message) }
                }
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }

    /**
     * 退出登录：通知服务端（只是确认），然后删掉本机保存的 token。
     * 服务端保存的账号与后台任务不受影响，其它设备上的登录也不受影响。
     */
    fun logout() {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true) }
        viewModelScope.launch {
            try {
                api.logout()
            } catch (_: ApiException) {
                // 服务端不可达也照常退出：清掉本机凭证即可。
            }
            clearSession()
            _state.update {
                it.copy(
                    account = null,
                    loaded = true,
                    online = true,
                    banner = null,
                    busy = false,
                    toast = "已退出登录",
                )
            }
        }
    }

    private fun clearSession() {
        tokenStore.clear()
        UplusSession.token = null
        accountEtag = null
    }
}
