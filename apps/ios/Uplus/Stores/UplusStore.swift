import Combine
import Foundation

/// 持有“自己的”账号状态与界面动作。
/// 服务端可以服务多个账号，但这个 App 只使用 Keychain 里的会话 token，
/// 因此只能看到和修改 token 对应的那一个账号。
@MainActor
final class UplusStore: ObservableObject {
    /// 当前登录的账号；nil 表示还没有登录。
    @Published private(set) var account: Account?
    /// 是否已经完成过一次请求（首次进入时显示“正在连接”）。
    @Published private(set) var loaded = false
    @Published private(set) var online = true
    /// 顶部常驻错误横幅：连接失败、被 Cloudflare 拦截等。
    @Published private(set) var banner: String?
    @Published private(set) var lastUpdated = Date()
    /// 正在修改开关 / 签到时间 / 退出登录。
    @Published private(set) var busy = false
    @Published private(set) var loggingIn = false
    @Published private(set) var sendingCaptcha = false
    /// 一次性提示，显示一会儿后清空。
    @Published var toast: String?

    private let api = UplusAPI()
    private var hasToken: Bool
    private var accountETag: String?
    private var isRefreshing = false

    init() {
        hasToken = TokenStore.load() != nil
    }

    /// 前台每秒刷新一次；视图消失（退到后台）时 Task 会被取消。
    func runPolling() async {
        while !Task.isCancelled {
            await refresh()
            try? await Task.sleep(nanoseconds: 1_000_000_000)
        }
    }

    /// 拉取一次自己的账号。带上 ETag，账号状态没变时服务端返回 304，不传正文。
    func refresh() async {
        guard hasToken else {
            if !loaded { loaded = true }
            return
        }
        if isRefreshing { return }
        isRefreshing = true
        defer { isRefreshing = false }

        do {
            let fetch = try await api.account(etag: accountETag)
            loaded = true
            online = true
            banner = nil
            lastUpdated = Date()
            if !fetch.notModified {
                account = fetch.account
                accountETag = fetch.etag
            }
        } catch is CancellationError {
            return
        } catch let error as APIError where error.statusCode == 401 {
            // token 失效（或服务端换了签名密钥）：清掉本机凭证，回到登录页。
            handleUnauthorized(error)
        } catch {
            loaded = true
            online = false
            banner = errorText(error)
        }
    }

    func consumeToast() {
        toast = nil
    }

    func sendCaptcha(phone: String) async -> String? {
        guard !sendingCaptcha else { return nil }
        sendingCaptcha = true
        defer { sendingCaptcha = false }
        do {
            try await api.sendCaptcha(phone: phone.trimmingCharacters(in: .whitespacesAndNewlines))
            return nil
        } catch {
            return errorText(error)
        }
    }

    func loginWithPassword(phone: String, password: String) async -> String? {
        guard !loggingIn else { return nil }
        loggingIn = true
        defer { loggingIn = false }
        do {
            let response = try await api.loginWithPassword(
                phone: phone.trimmingCharacters(in: .whitespacesAndNewlines),
                password: password
            )
            return applyLogin(response)
        } catch {
            return errorText(error)
        }
    }

    func loginWithCaptcha(phone: String, captcha: String) async -> String? {
        guard !loggingIn else { return nil }
        loggingIn = true
        defer { loggingIn = false }
        do {
            let response = try await api.loginWithCaptcha(
                phone: phone.trimmingCharacters(in: .whitespacesAndNewlines),
                captcha: captcha.trimmingCharacters(in: .whitespacesAndNewlines)
            )
            return applyLogin(response)
        } catch {
            return errorText(error)
        }
    }

    /// 登录成功：把 token 存进 Keychain，并显示返回的自己的账号。
    private func applyLogin(_ response: LoginResponse) -> String? {
        guard let value = response.account else {
            return "服务端没有返回账号信息"
        }
        TokenStore.save(response.token)
        hasToken = true
        accountETag = nil
        account = value
        loaded = true
        online = true
        banner = nil
        toast = "登录成功"
        return nil
    }

    func setSignInEnabled(_ enabled: Bool) {
        update(signInEnabled: enabled)
    }

    func setHomeworkEnabled(_ enabled: Bool) {
        update(homeworkEnabled: enabled)
    }

    func setSignInSeconds(_ seconds: Int) {
        update(time: seconds)
    }

    /// 先乐观更新本地状态，失败则整份回滚到操作前的账号快照。
    private func update(signInEnabled: Bool? = nil, homeworkEnabled: Bool? = nil, time: Int? = nil) {
        guard !busy, let snapshot = account else { return }
        var optimistic = snapshot
        if let signInEnabled { optimistic.signInEnabled = signInEnabled }
        if let homeworkEnabled { optimistic.homeworkEnabled = homeworkEnabled }
        if let time { optimistic.time = time }
        account = optimistic
        busy = true

        Task { [weak self] in
            guard let self else { return }
            defer { self.busy = false }
            do {
                self.account = try await self.api.updateSettings(
                    signInEnabled: signInEnabled,
                    homeworkEnabled: homeworkEnabled,
                    time: time
                )
            } catch let error as APIError where error.statusCode == 401 {
                self.handleUnauthorized(error)
            } catch {
                self.account = snapshot
                self.toast = self.errorText(error)
            }
        }
    }

    /// 退出登录：通知服务端（只是确认），然后删除 Keychain 里的 token。
    /// 服务端保存的账号与后台任务不受影响，其它设备上的登录也不受影响。
    func logout() {
        guard !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            try? await api.logout()
            clearSession()
            account = nil
            loaded = true
            online = true
            banner = nil
            toast = "已退出登录"
        }
    }

    private func handleUnauthorized(_ error: APIError) {
        clearSession()
        account = nil
        loaded = true
        online = true
        banner = nil
        toast = error.message
    }

    private func clearSession() {
        TokenStore.clear()
        hasToken = false
        accountETag = nil
    }

    private func errorText(_ error: Error) -> String {
        (error as? APIError)?.message ?? error.localizedDescription
    }
}
