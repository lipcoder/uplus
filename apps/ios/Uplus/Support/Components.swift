import SwiftUI

/// 白底、圆角、细边框的卡片容器。
struct CardBackground: ViewModifier {
    func body(content: Content) -> some View {
        content
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: 18, style: .continuous).fill(Theme.card)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous).stroke(Theme.line, lineWidth: 1)
            )
    }
}

extension View {
    func cardStyle() -> some View {
        modifier(CardBackground())
    }
}

/// 签到 / 作业状态条。
struct StatusPill: View {
    let text: String
    var active: Bool = false

    var body: some View {
        Text(text.isEmpty ? "—" : text)
            .font(.system(size: 12))
            .lineSpacing(2)
            .foregroundStyle(active ? Theme.onAccentSoft : Theme.muted)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 10)
            .padding(.vertical, 7)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(active ? Theme.accentSoft : Theme.panel)
            )
    }
}

struct ErrorText: View {
    private let message: String

    init(_ message: String) {
        self.message = message
    }

    var body: some View {
        Text(message)
            .font(.system(size: 12))
            .foregroundStyle(Theme.danger)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct SuccessText: View {
    private let message: String

    init(_ message: String) {
        self.message = message
    }

    var body: some View {
        Text(message)
            .font(.system(size: 12))
            .foregroundStyle(Theme.accent)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct LoadingRow: View {
    private let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        HStack(spacing: 8) {
            ProgressView().scaleEffect(0.8)
            Text(text).font(.system(size: 12)).foregroundStyle(Theme.muted)
            Spacer(minLength: 0)
        }
    }
}

/// 底部一次性的轻提示。
struct ToastView: View {
    let message: String

    var body: some View {
        Text(message)
            .font(.system(size: 13, weight: .medium))
            .foregroundStyle(.white)
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
            .background(Capsule().fill(Color.black.opacity(0.82)))
    }
}

/// 连接失败时顶部的常驻横幅。
struct ConnectionBanner: View {
    let message: String
    let onRetry: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 8) {
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.danger)
                .frame(maxWidth: .infinity, alignment: .leading)
            Button("重试", action: onRetry)
                .font(.system(size: 13))
                .foregroundStyle(Theme.danger)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(Theme.dangerSoft)
    }
}
