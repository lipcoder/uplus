import SwiftUI

@main
struct UplusApp: App {
    @StateObject private var store = UplusStore()

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(store)
                .tint(Theme.accent)
                .preferredColorScheme(.light)
        }
    }
}
