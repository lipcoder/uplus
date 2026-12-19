import SwiftUI

struct RootView: View {
    @EnvironmentObject private var store: UplusStore
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        ZStack(alignment: .bottom) {
            content
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(Theme.background.ignoresSafeArea())

            if let toast = store.toast {
                ToastView(message: toast)
                    .padding(.bottom, 32)
                    .transition(.opacity)
                    .task(id: toast) {
                        try? await Task.sleep(nanoseconds: 2_000_000_000)
                        if store.toast == toast {
                            store.consumeToast()
                        }
                    }
            }
        }
        .animation(.easeInOut(duration: 0.2), value: store.toast)
        .task(id: scenePhase) {
            // 只在前台轮询；退到后台时 SwiftUI 会取消这个 Task。
            guard scenePhase == .active else { return }
            await store.runPolling()
        }
    }

    @ViewBuilder
    private var content: some View {
        if !store.loaded {
            LoadingView()
        } else if store.account != nil {
            HomeView()
        } else if store.online {
            LoginView()
        } else {
            OfflineView(message: store.banner)
        }
    }
}

private struct LoadingView: View {
    var body: some View {
        VStack(spacing: 14) {
            ProgressView()
            Text("正在连接服务端…")
                .font(.system(size: 13))
                .foregroundStyle(Theme.muted)
        }
    }
}

private struct OfflineView: View {
    let message: String?
    @EnvironmentObject private var store: UplusStore

    var body: some View {
        VStack(spacing: 10) {
            Text("连不上服务端")
                .font(.system(size: 17, weight: .semibold))
                .foregroundStyle(Theme.text)
            if let message {
                Text(message)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.danger)
                    .multilineTextAlignment(.center)
            }
            Text("请检查手机网络，以及服务端是否在运行。\n服务端地址写在 ServerConfig 里，改地址需要重新打包。")
                .font(.system(size: 13))
                .lineSpacing(4)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.center)
            Button("重试") {
                Task { await store.refresh() }
            }
            .buttonStyle(.borderedProminent)
            .padding(.top, 6)
        }
        .padding(32)
    }
}

struct HomeView: View {
    var body: some View {
        TabView {
            AccountTabView()
                .tabItem { Label("账号", systemImage: "person.crop.circle") }
            ExperimentsView()
                .tabItem { Label("实验报告", systemImage: "doc.text") }
        }
    }
}
