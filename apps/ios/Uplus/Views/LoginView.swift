import SwiftUI

/// 首次使用（还没有会话 token）时的登录页。支持密码登录和短信验证码登录。
struct LoginView: View {
    @EnvironmentObject private var store: UplusStore

    @State private var mode = 0 // 0 = 密码登录，1 = 验证码登录
    @State private var phone = ""
    @State private var password = ""
    @State private var captcha = ""
    @State private var error: String?
    @State private var countdown = 0

    private var phoneValid: Bool { phone.count == 11 }

    private var canSubmit: Bool {
        guard !store.loggingIn, phoneValid else { return false }
        return mode == 0 ? !password.isEmpty : !captcha.isEmpty
    }

    var body: some View {
        ScrollView {
            VStack(spacing: 14) {
                Spacer(minLength: 28)

                Text("UPLUS")
                    .font(.system(size: 34, weight: .heavy))
                    .kerning(4)
                    .foregroundStyle(Theme.text)
                Text("登录你的 U+ 账号")
                    .font(.system(size: 15))
                    .foregroundStyle(Theme.muted)
                Text("登录后这里只显示你自己的 U+ 账号。\n服务端可以服务多个账号，彼此看不到对方的数据。")
                    .font(.system(size: 12))
                    .multilineTextAlignment(.center)
                    .lineSpacing(3)
                    .foregroundStyle(Theme.muted)

                VStack(spacing: 12) {
                    Picker("登录方式", selection: $mode) {
                        Text("密码登录").tag(0)
                        Text("验证码登录").tag(1)
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: mode) { _ in
                        error = nil
                    }

                    TextField("手机号", text: Binding(
                        get: { phone },
                        set: { newValue in
                            phone = String(newValue.filter { $0.isNumber }.prefix(11))
                            error = nil
                        }
                    ))
                    .keyboardType(.numberPad)
                    .textContentType(.telephoneNumber)
                    .disabled(store.loggingIn)
                    .fieldStyle()

                    if mode == 0 {
                        SecureField("密码", text: Binding(
                            get: { password },
                            set: { newValue in
                                password = newValue
                                error = nil
                            }
                        ))
                        .textContentType(.password)
                        .disabled(store.loggingIn)
                        .fieldStyle()
                    } else {
                        HStack(spacing: 8) {
                            TextField("短信验证码", text: Binding(
                                get: { captcha },
                                set: { newValue in
                                    captcha = String(newValue.filter { $0.isNumber }.prefix(6))
                                    error = nil
                                }
                            ))
                            .keyboardType(.numberPad)
                            .textContentType(.oneTimeCode)
                            .disabled(store.loggingIn)
                            .fieldStyle()

                            Button {
                                sendCaptcha()
                            } label: {
                                Text(sendButtonTitle)
                                    .font(.system(size: 12))
                                    .multilineTextAlignment(.center)
                            }
                            .buttonStyle(.bordered)
                            .disabled(store.sendingCaptcha || countdown > 0 || store.loggingIn)
                        }
                    }

                    if let error {
                        ErrorText(error)
                    }

                    Button {
                        submit()
                    } label: {
                        HStack(spacing: 8) {
                            if store.loggingIn {
                                ProgressView().tint(.white)
                            }
                            Text(store.loggingIn ? "正在登录…" : "登录")
                        }
                        .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.accent)
                    .disabled(!canSubmit)
                }
                .padding(16)
                .background(
                    RoundedRectangle(cornerRadius: 20, style: .continuous).fill(Theme.card)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 20, style: .continuous).stroke(Theme.line, lineWidth: 1)
                )

                Text("密码登录会保存密码，登录失效后服务端可以自动重新认证；验证码登录不会保存密码。")
                    .font(.system(size: 11))
                    .multilineTextAlignment(.center)
                    .foregroundStyle(Theme.muted)
                Text("服务端：\(ServerConfig.baseURL.absoluteString)")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.muted.opacity(0.8))
                Spacer(minLength: 20)
            }
            .padding(.horizontal, 22)
            .padding(.vertical, 24)
        }
        .background(Theme.background.ignoresSafeArea())
        .scrollDismissesKeyboard(.interactively)
        .task(id: countdown) {
            guard countdown > 0 else { return }
            try? await Task.sleep(nanoseconds: 1_000_000_000)
            if !Task.isCancelled {
                countdown -= 1
            }
        }
    }

    private var sendButtonTitle: String {
        if countdown > 0 { return "\(countdown)s 后重发" }
        if store.sendingCaptcha { return "发送中…" }
        return "发送验证码"
    }

    private func sendCaptcha() {
        guard countdown == 0, phoneValid else {
            error = "请先填写 11 位手机号"
            return
        }
        error = nil
        Task { @MainActor in
            let message = await store.sendCaptcha(phone: phone)
            if let message {
                error = message
            } else {
                countdown = 60
            }
        }
    }

    private func submit() {
        guard canSubmit else { return }
        error = nil
        Task { @MainActor in
            let message: String?
            if mode == 0 {
                message = await store.loginWithPassword(phone: phone, password: password)
            } else {
                message = await store.loginWithCaptcha(phone: phone, captcha: captcha)
            }
            if let message {
                error = message
            }
        }
    }
}
