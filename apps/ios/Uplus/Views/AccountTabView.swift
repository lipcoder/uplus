import SwiftUI

/// 账号页：显示当前登录账号的签到 / 作业状态与设置（只对应自己的账号）。
struct AccountTabView: View {
    @EnvironmentObject private var store: UplusStore

    @State private var secondsText = ""
    @State private var showLogoutConfirm = false
    @FocusState private var secondsFocused: Bool

    private var secondsValue: Int? { Int(secondsText) }
    private var secondsValid: Bool {
        guard let value = secondsValue else { return false }
        return (1...86400).contains(value)
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                if let account = store.account {
                    VStack(alignment: .leading, spacing: 14) {
                        connectionLine
                        if let banner = store.banner {
                            ConnectionBanner(message: banner) {
                                Task { await store.refresh() }
                            }
                            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                        }
                        accountCard(account)
                        if account.homeworkEnabled,
                           let courses = account.homework.courses,
                           !courses.isEmpty {
                            coursePanel(courses)
                        }
                        footnote(account)
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                }
            }
            .background(Theme.background.ignoresSafeArea())
            .navigationTitle("UPLUS")
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Button("刷新") {
                        Task { await store.refresh() }
                    }
                }
            }
            .confirmationDialog("退出登录", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
                Button("退出登录", role: .destructive) {
                    store.logout()
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("退出后这台设备会清除登录凭证，不再显示当前账号的数据；服务端保存的账号与后台任务不受影响。下次使用需要重新登录。")
            }
            .onAppear {
                secondsText = String(store.account?.time ?? 0)
            }
            .onChange(of: store.account?.time) { newValue in
                if !secondsFocused, let newValue {
                    secondsText = String(newValue)
                }
            }
        }
    }

    private var connectionLine: some View {
        HStack(spacing: 6) {
            Circle()
                .fill(store.online ? Theme.accent : Theme.danger)
                .frame(width: 7, height: 7)
            Text(store.online ? "自动更新 · \(timeString(store.lastUpdated))" : "连接中断 · 正在重试")
                .font(.system(size: 12))
                .foregroundStyle(store.online ? Theme.accent : Theme.danger)
            Spacer(minLength: 0)
        }
    }

    private func timeString(_ date: Date) -> String {
        let formatter = DateFormatter()
        formatter.dateFormat = "HH:mm:ss"
        return formatter.string(from: date)
    }

    private func accountCard(_ account: Account) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(account.maskedPhone)
                        .font(.system(size: 17, weight: .bold))
                        .foregroundStyle(Theme.text)
                    Text("仅自己可见的 U+ 账号")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.muted)
                }
                Spacer(minLength: 4)
                if store.busy {
                    ProgressView().scaleEffect(0.8)
                }
                Button("退出登录") {
                    showLogoutConfirm = true
                }
                .font(.system(size: 13))
                .foregroundStyle(Theme.danger)
                .disabled(store.busy)
            }

            HStack(alignment: .top, spacing: 8) {
                Text("签到")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.muted)
                    .frame(width: 30, alignment: .leading)
                StatusPill(text: account.signIn.status, active: account.signInEnabled)
            }

            if let remaining = account.signIn.remainingSeconds {
                Text("本次签到剩余 \(remaining) 秒")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.muted)
            }

            if let code = account.signIn.signInCode, !code.isEmpty {
                HStack(spacing: 10) {
                    Text("签到码")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.onAccentSoft)
                    Text(code)
                        .font(.system(size: 20, weight: .bold))
                        .kerning(2)
                        .foregroundStyle(Theme.onAccentSoft)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(
                    RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Theme.accentSoft)
                )
            }

            HStack(alignment: .top, spacing: 8) {
                Text("作业")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.muted)
                    .frame(width: 30, alignment: .leading)
                StatusPill(text: account.homework.status, active: account.homeworkEnabled)
            }

            Divider().overlay(Theme.line)

            Toggle("自动签到", isOn: Binding(
                get: { account.signInEnabled },
                set: { store.setSignInEnabled($0) }
            ))
            .font(.system(size: 14))
            .tint(Theme.accent)
            .disabled(store.busy)

            Toggle("自动作业", isOn: Binding(
                get: { account.homeworkEnabled },
                set: { store.setHomeworkEnabled($0) }
            ))
            .font(.system(size: 14))
            .tint(Theme.accent)
            .disabled(store.busy)

            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("签到时间")
                        .font(.system(size: 14))
                        .foregroundStyle(Theme.text)
                    Text("本次签到剩余多少秒时执行")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.muted)
                }
                Spacer(minLength: 4)
                TextField("秒", text: $secondsText)
                    .keyboardType(.numberPad)
                    .multilineTextAlignment(.center)
                    .frame(width: 64)
                    .focused($secondsFocused)
                    .disabled(store.busy)
                    .fieldStyle()
                Button("保存") {
                    if let seconds = secondsValue, (1...86400).contains(seconds) {
                        store.setSignInSeconds(seconds)
                        secondsFocused = false
                    }
                }
                .font(.system(size: 13))
                .disabled(store.busy || !secondsValid || secondsValue == account.time)
            }

            Text("最近签到：\(TextFormat.lastTime(account.lastTime) ?? "—")")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)
        }
        .cardStyle()
    }

    private func coursePanel(_ courses: [CourseHomework]) -> some View {
        let withHomework = courses.filter { $0.hasHomework }.count
        return VStack(alignment: .leading, spacing: 10) {
            Text("课程作业")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.text)
            Text("\(withHomework) 门有作业 / 共 \(courses.count) 门")
                .font(.system(size: 11))
                .foregroundStyle(Theme.muted)
            ForEach(courses.indices, id: \.self) { index in
                courseRow(courses[index])
            }
        }
        .cardStyle()
    }

    private func courseRow(_ course: CourseHomework) -> some View {
        let hasError = !(course.error ?? "").isEmpty
        let tone: (background: Color, foreground: Color) = {
            if hasError { return (Theme.dangerSoft, Theme.danger) }
            if !course.hasHomework { return (Theme.panel, Theme.muted) }
            if course.hasTodo { return (Theme.warningSoft, Theme.warning) }
            return (Theme.accentSoft, Theme.onAccentSoft)
        }()

        return HStack(alignment: .center, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(course.name.isEmpty ? "未命名课程" : course.name)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.text)
                if let warning = course.warning, !warning.isEmpty {
                    Text(warning)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.muted)
                }
            }
            Spacer(minLength: 4)
            Text(course.displayLabel)
                .font(.system(size: 11))
                .foregroundStyle(tone.foreground)
                .padding(.horizontal, 9)
                .padding(.vertical, 4)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous).fill(tone.background)
                )
        }
    }

    private func footnote(_ account: Account) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("签到时间：本次签到剩余多少秒时自动签到，例如 10 表示结束前 10 秒。")
            Text("自动作业：服务端定时检查待作答作业并调用 AI 提交，需要在服务端配置 UPLUS_AI_TOKEN。")
            if !account.signInEnabled && !account.homeworkEnabled {
                Text("打开开关后，服务端会立即开始后台任务；退出登录只会清除本机凭证，不会删除服务端账号。")
            }
            Text("服务端：\(ServerConfig.baseURL.absoluteString)")
        }
        .font(.system(size: 11))
        .lineSpacing(3)
        .foregroundStyle(Theme.muted)
        .padding(.top, 4)
    }
}
