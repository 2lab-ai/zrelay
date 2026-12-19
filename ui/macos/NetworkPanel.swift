import AppKit

extension NetworkState {
    var label: String {
        switch self {
        case .online: return text("Connected", "연결됨")
        case .offline: return text("Unreachable", "응답 없음")
        case .captive: return text("Check sign-in", "망 로그인 확인")
        case .needsLogin: return text("Login required", "로그인 필요")
        case .stopped: return text("Off", "꺼짐")
        case .degraded: return text("Limited", "일부 제한")
        case .missing: return text("CLI not found", "CLI 없음")
        case .unknown: return text("Unknown", "미확인")
        }
    }

    var mark: String {
        switch self {
        case .online: return "checkmark"
        case .offline, .stopped: return "xmark"
        case .unknown, .missing: return "questionmark"
        default: return "exclamationmark"
        }
    }

    var tint: NSColor {
        switch self {
        case .online: return .systemGreen
        case .offline: return .systemRed
        case .unknown, .missing, .stopped: return .secondaryLabelColor
        default: return .systemOrange
        }
    }
}

@MainActor
final class NetworkPanel {
    let view = NSView(frame: NSRect(x: 0, y: 0, width: 316, height: 113))
    private let clock = DateFormatter()
    private let down = NSTextField(labelWithString: "")
    private let up = NSTextField(labelWithString: "")
    private let internet = NSTextField(labelWithString: "")
    private let tailscale = NSTextField(labelWithString: "")
    private let internetTime = NSTextField(labelWithString: "")
    private let tailscaleTime = NSTextField(labelWithString: "")
    private let internetIcon = NSImageView()
    private let tailscaleIcon = NSImageView()
    private var previous = ""
    private var barImage: NSImage?

    init() {
        clock.dateFormat = "HH:mm:ss"
        for (field, x, title, icon) in [(down, 16, text("Download", "다운로드"), "arrow.down"),
                                        (up, 165, text("Upload", "업로드"), "arrow.up")] {
            symbol(icon, x, 91, 12)
            let caption = NSTextField(labelWithString: title)
            place(caption, x + 16, 89, 118, 16, .systemFont(ofSize: 11, weight: .medium))
            caption.textColor = .secondaryLabelColor
            place(field, x, 64, 140, 24, .monospacedDigitSystemFont(ofSize: 18, weight: .semibold))
        }
        let rule = NSBox(frame: NSRect(x: 16, y: 55, width: 284, height: 1))
        rule.boxType = .separator
        view.addSubview(rule)
        for (field, time, icon, y, title, name) in [
            (internet, internetTime, internetIcon, 30, text("Internet", "인터넷"), "globe"),
            (tailscale, tailscaleTime, tailscaleIcon, 7, "Tailscale", "t.circle")
        ] {
            symbol(name, 16, y, 16)
            place(NSTextField(labelWithString: title), 37, y, 74, 17, .systemFont(ofSize: 13))
            icon.frame = NSRect(x: 115, y: y + 1, width: 14, height: 14)
            view.addSubview(icon)
            place(field, 134, y, 106, 17, .systemFont(ofSize: 12, weight: .medium))
            place(time, 240, y, 60, 17, .monospacedDigitSystemFont(ofSize: 11, weight: .regular))
            time.textColor = .secondaryLabelColor
            time.alignment = .right
        }
        internet.toolTip = text("HTTPS checks at Google and Cloudflare", "Google·Cloudflare HTTPS 응답 확인")
        tailscale.toolTip = text("Local Tailscale status, not a peer ping", "이 Mac의 Tailscale 상태입니다. 다른 기기와의 통신은 별도 확인이 필요합니다.")
    }

    private func symbol(_ name: String, _ x: Int, _ y: Int, _ side: Int) {
        let image = NSImageView(frame: NSRect(x: x, y: y, width: side, height: side))
        image.image = NSImage(systemSymbolName: name, accessibilityDescription: nil)
        image.contentTintColor = .secondaryLabelColor
        view.addSubview(image)
    }

    private func place(_ label: NSTextField, _ x: Int, _ y: Int, _ width: Int, _ height: Int, _ font: NSFont) {
        label.frame = NSRect(x: x, y: y, width: width, height: height)
        label.font = font
        label.lineBreakMode = .byTruncatingTail
        view.addSubview(label)
    }

    static func rate(_ bytes: Double?, compact: Bool = false) -> String {
        guard var value = bytes, value.isFinite, value >= 0 else { return "—" }
        let units = ["B", "KB", "MB", "GB", "TB"]
        var i = 0
        while value >= 999.5 && i + 1 < units.count { value /= 1000; i += 1 }
        let number = String(format: i > 0 && value < 99.95 ? "%.1f" : "%.0f", value)
        return number + (compact ? "" : " ") + units[i] + "/s"
    }

    func update(_ snapshot: NetworkSnapshot) {
        down.stringValue = Self.rate(snapshot.downloadBps)
        up.stringValue = Self.rate(snapshot.uploadBps)
        down.toolTip = snapshot.interface
        up.toolTip = snapshot.interface
        for (field, time, icon, state, date) in [
            (internet, internetTime, internetIcon, snapshot.internet, snapshot.lastInternet),
            (tailscale, tailscaleTime, tailscaleIcon, snapshot.tailscale, snapshot.lastTailscale)
        ] {
            field.stringValue = state.label
            time.stringValue = date.map(clock.string(from:)) ?? "—"
            time.toolTip = text("Last checked", "마지막 확인 시각")
            let name = state.mark + ".circle.fill"
            if icon.identifier?.rawValue != name {
                icon.image = NSImage(systemSymbolName: name, accessibilityDescription: nil)
                icon.identifier = NSUserInterfaceItemIdentifier(name)
            }
            icon.contentTintColor = state.tint
        }
    }

    // Fixed-width template artwork keeps adjacent menu extras still. The two
    // marks are readable even without colour, in light and dark menu bars.
    func image(_ snapshot: NetworkSnapshot, phase: Phase, rates: Bool) -> NSImage {
        let lines = rates ? ["↓ " + Self.rate(snapshot.downloadBps, compact: true),
                             "↑ " + Self.rate(snapshot.uploadBps, compact: true)] : []
        let keys = [phase.symbol, "globe", snapshot.internet.mark, "t.circle", snapshot.tailscale.mark]
        let key = (keys + lines).joined(separator: "|")
        if previous == key, let image = barImage { return image }
        let image = NSImage(size: NSSize(width: rates ? 138 : 74, height: 20))
        image.lockFocus()
        for (n, x, size) in [(0, 0, 15), (1, 20, 14), (2, 35, 10), (3, 49, 14), (4, 64, 10)] {
            let icon = NSImage(systemSymbolName: keys[n], accessibilityDescription: nil)?
                .withSymbolConfiguration(.init(pointSize: CGFloat(size), weight: n == 2 || n == 4 ? .heavy : .medium))
            guard let icon = icon else { continue }
            let scale = CGFloat(size) / max(icon.size.width, icon.size.height)
            let h = icon.size.height * scale, w = icon.size.width * scale
            icon.draw(in: NSRect(x: CGFloat(x) + (CGFloat(size)-w)/2, y: (20-h)/2, width: w, height: h))
        }
        for (index, line) in lines.enumerated() {
            let attrs: [NSAttributedString.Key: Any] = [
                .font: NSFont.monospacedSystemFont(ofSize: 9.2, weight: .semibold), .foregroundColor: NSColor.black
            ]
            (line as NSString).draw(at: NSPoint(x: 78, y: index == 0 ? 9 : -1), withAttributes: attrs)
        }
        image.unlockFocus()
        image.isTemplate = true
        previous = key
        barImage = image
        return image
    }
}
