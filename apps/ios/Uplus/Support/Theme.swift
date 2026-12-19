import SwiftUI

extension Color {
    init(hex: UInt32) {
        let red = Double((hex >> 16) & 0xFF) / 255.0
        let green = Double((hex >> 8) & 0xFF) / 255.0
        let blue = Double(hex & 0xFF) / 255.0
        self.init(red: red, green: green, blue: blue)
    }
}

/// 薄荷绿主色 + 浅色背景的单一浅色主题（与 Android 客户端同一套配色）。
enum Theme {
    static let accent = Color(hex: 0x167A61)
    static let accentSoft = Color(hex: 0xE8F5EE)
    static let onAccentSoft = Color(hex: 0x087457)
    static let background = Color(hex: 0xF4F6F5)
    static let card = Color.white
    static let text = Color(hex: 0x172B29)
    static let muted = Color(hex: 0x60756D)
    static let faint = Color(hex: 0x8A9C92)
    static let line = Color(hex: 0xDFE7E3)
    static let panel = Color(hex: 0xF1F4F2)
    static let danger = Color(hex: 0xA33F29)
    static let dangerSoft = Color(hex: 0xFFF0EB)
    static let warning = Color(hex: 0x9A5B16)
    static let warningSoft = Color(hex: 0xFFF2E2)
}

enum TextFormat {
    /// RFC3339 时间转成本地“月-日 时:分”，解析失败时原样显示。
    static func lastTime(_ raw: String?) -> String? {
        guard let raw, !raw.isEmpty else { return nil }
        let parser = ISO8601DateFormatter()
        parser.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        var date = parser.date(from: raw)
        if date == nil {
            parser.formatOptions = [.withInternetDateTime]
            date = parser.date(from: raw)
        }
        guard let date else { return raw }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = "MM-dd HH:mm"
        return formatter.string(from: date)
    }
}
