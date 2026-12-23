#if NETWORK_FIXTURES
import AppKit

// Offline AppKit render gate. Only compiled in the separate fixture target.
// No status item, connect process, timer or network request is started.
@MainActor
func renderFixtures() {
    let out = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
    checkOfflineScan()
    let dark = CommandLine.arguments.contains("--dark")
    let appearance = NSAppearance(named: dark ? .darkAqua : .aqua)!
    // Close to the menu material. AppKit draws the real one only on screen.
    let menuFill = NSColor(white: dark ? 0.17 : 0.965, alpha: 1)
    let barFill = NSColor(white: dark ? 0.13 : 0.90, alpha: 1)
    let suffix = language + (dark ? "-dark" : "-light")
    var flaws: [String] = []

    func check(_ view: NSView, _ file: String) {
        flaws += (clippedText(in: view) + readableText(in: view).filter(isJoined)).map { "\(file): \($0)" }
    }

    func save(_ rep: NSBitmapImageRep, _ file: String) {
        let data = rep.representation(using: .png, properties: [:])!
        try! data.write(to: out.appendingPathComponent(file + "-" + suffix + ".png"))
    }

    // Render at 2x whatever the attached display is.
    func capture(_ view: NSView) -> NSBitmapImageRep {
        let size = view.bounds.size
        let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size.width * 2), pixelsHigh: Int(size.height * 2),
                                      bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                      colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        bitmap.size = size
        view.cacheDisplay(in: view.bounds, to: bitmap)
        return bitmap
    }

    func renderView(_ view: NSView, _ file: String, on fill: NSColor) {
        let window = NSWindow(contentRect: view.bounds, styleMask: [.borderless],
                              backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        let host = FillView(frame: view.bounds)
        host.fill = fill
        host.addSubview(view)
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        host.displayIfNeeded()
        check(host, file)
        save(capture(host), file)
        window.close()
    }

    // Use the real menu's panel, visible actions, icons and enabled states.
    // AppKit's native popup is not opened in an offline fixture.
    func renderMenu(_ menu: NSMenu, _ name: String) {
        var items = menu.items.filter { !$0.isHidden }
        items = items.enumerated().filter { !($1.isSeparatorItem && ($0 == 0 || items[$0 - 1].isSeparatorItem)) }.map { $0.element }
        func height(_ item: NSMenuItem) -> CGFloat {
            item.view?.frame.height ?? (item.isSeparatorItem ? 11 : 24)
        }
        let width: CGFloat = 320
        let total = items.reduce(CGFloat(6)) { $0 + height($1) }
        let view = NSView(frame: NSRect(x: 0, y: 0, width: width, height: total))
        var y = total
        func label(_ string: String, _ frame: NSRect, _ color: NSColor, right: Bool = false) {
            let field = NSTextField(labelWithString: string)
            field.textColor = color
            field.font = .menuFont(ofSize: 13)
            field.alignment = right ? .right : .left
            field.frame = frame
            view.addSubview(field)
        }
        for item in items {
            y -= height(item)
            if let panel = item.view {
                let host = NSView(frame: NSRect(x: 0, y: y, width: panel.frame.width, height: panel.frame.height))
                item.view = nil
                host.addSubview(panel)
                panel.setFrameOrigin(.zero)
                view.addSubview(host)
            } else if item.isSeparatorItem {
                let rule = NSBox(frame: NSRect(x: 16, y: y + 5, width: width - 32, height: 1))
                rule.boxType = .separator
                view.addSubview(rule)
            } else {
                let color: NSColor = item.isEnabled ? .labelColor : .disabledControlTextColor
                if item.state == .on { label("✓", NSRect(x: 16, y: y + 2, width: 16, height: 19), color) }
                label(item.title, NSRect(x: 32, y: y + 2, width: 236, height: 19), color)
                let key = item.submenu != nil ? "›" : item.keyEquivalent.isEmpty ? "" : "⌘" + item.keyEquivalent.uppercased()
                label(key, NSRect(x: 260, y: y + 2, width: 44, height: 19), .tertiaryLabelColor, right: true)
            }
        }
        renderView(view, name, on: menuFill)
        flaws += menu.items.flatMap { [$0] + ($0.submenu?.items ?? []) }.flatMap { [$0.title, $0.toolTip ?? ""] }
            .filter(isJoined).map { "\(name): \($0)" }
    }

    appearance.performAsCurrentDrawingAppearance {
        let states = healthStates()
        for (name, value) in states {
            let card = NetworkPanel()
            card.update(value)
            renderView(card.view, "menu-" + name, on: menuFill)
            let details = NetworkPanel(detail: true)
            details.update(value)
            RelayApp().dress(details, showing: value, joinFailure: name == "join-failed")
            details.view.setFrameSize(details.fittingSize)
            renderView(details.view, "details-" + name, on: .windowBackgroundColor)
            renderView(BarSample([value], names: [], compact: false), "bar-" + name, on: barFill)
        }
        let names = states.map { $0.0 }, values = states.map { $0.1 }
        renderView(BarSample(values, names: names, compact: false), "bar-all", on: barFill)
        renderView(BarSample(values, names: names, compact: true), "bar-all-glyph", on: barFill)
        for name in ["connected", "tailscale-broken", "phone-silent", "reconnecting", "timeout"] {
            renderView(HousingSample(states.first { $0.0 == name }!.1), "pill-" + name,
                       on: NSColor(calibratedHue: 0.6, saturation: 0.35, brightness: dark ? 0.35 : 0.85, alpha: 1))
        }

        for (name, value) in states where ["connected", "default", "reconnecting", "approval", "searching", "not-found", "permission",
                                           "join-failed", "denied", "idle", "phone-silent", "tailscale-broken"].contains(name) {
            renderMenu(RelayApp().menu(showing: value, joinFailure: name == "join-failed"), "actions-" + name)
        }
        renderView(QRScanner.previewView().view, "scan", on: .windowBackgroundColor)
        for (file, prompt) in [("confirm-network", QRScanner.confirmation("DIRECT-xy-zRelay-demo")),
                               ("choose-device", RelayApp.peerPrompt([PeerChoice(name: "office-mac", ip: "100.64.1.2")!]).0),
                               ("choose-device-none", RelayApp.peerPrompt([]).0),
                               ("code", RelayApp.codePrompt(invalid: false).0),
                               ("invalid-code", RelayApp.codePrompt(invalid: true).0)] {
            prompt.window.appearance = appearance
            prompt.layout()
            let view = prompt.window.contentView!
            view.layoutSubtreeIfNeeded()
            check(view, file)
            let bitmap = capture(view)
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
            NSColor.windowBackgroundColor.setFill()
            view.bounds.fill(using: .destinationOver)
            NSGraphicsContext.restoreGraphicsState()
            save(bitmap, file)
        }
    }
    precondition(flaws.isEmpty, "Clipped or joined text:\n" + flaws.joined(separator: "\n"))
}

// Every state people can meet, with invented measurements.
@MainActor
private func healthStates() -> [(String, StatusReadout)] {
    let now = Date(timeIntervalSince1970: 43_260)
    let approval = text("Mac 12CD-3456-78EF · 192.168.49.212 · Check both on the phone and allow.",
                        "Mac 12CD-3456-78EF · 192.168.49.212 · 휴대폰에서 두 값을 확인하고 승인하세요.")
    let lost = text("Lost contact with the phone. Trying again.", "휴대폰과 연결이 끊겼습니다. 다시 시도하고 있습니다.")
    let missing = text("Phone not found. Turn on All apps, restart sharing and check Wi-Fi and Local Network permission.",
                       "휴대폰을 찾지 못했습니다. 모든 앱을 켜고 공유를 다시 시작한 뒤 Wi-Fi와 로컬 네트워크 권한을 확인하세요.")
    let refused = text("The phone declined this Mac.", "휴대폰에서 이 Mac의 연결을 거절했습니다.")
    let unanswered = text("No approval yet. Open zRelay on your phone.", "아직 승인되지 않았습니다. 휴대폰에서 zRelay를 여세요.")

    func network(_ internet: NetworkState, _ tailscale: NetworkState, codes: [(Int, Int)] = [(204, 81), (204, 63)]) -> NetworkSnapshot {
        var net = NetworkSnapshot()
        net.downloadBps = 1_300_000
        net.uploadBps = 213_542
        net.internet = internet
        net.tailscale = tailscale
        net.lastTailscale = tailscale == .unknown ? nil : now.addingTimeInterval(-2)
        if internet != .unknown {
            net.lastInternet = now.addingTimeInterval(-11)
            net.internetChecks = codes.map { WebObservation(code: $0.0, elapsedMs: $0.1) }
        }
        return net
    }

    func link(_ times: [Int] = [14, 12, 13, 15, 12, 13, 16, 12, 13, 13], edit: (String) -> String = { $0 }) -> LinkHistory {
        var history = LinkHistory()
        for (index, ms) in times.enumerated() {
            let row = edit(testStats.replacingOccurrences(of: "12500", with: String(ms * 1000))
                .replacingOccurrences(of: "\"down\":5000", with: "\"down\":\(3_600_000 * (index + 1))")
                .replacingOccurrences(of: "\"up\":2000", with: "\"up\":\(330_000 * (index + 1))"))
            history.record(LinkStats.parse(row)!, at: Double(index * 3),
                           date: now.addingTimeInterval(Double((index - times.count) * 3 + 2)))
        }
        return history
    }

    // A negative time is a timeout and zero is an attempt without a result.
    func device(_ times: [Int], path: String = "Direct", waiting: Bool = false,
                name: String = text("Office Mac", "사무실 Mac")) -> PeerReadout {
        PeerReadout(PeerMonitor.preview(times.enumerated().map { index, ms in
            PeerSample(result: ms < 0 ? .loss : ms == 0 ? .unknown : .reply(latencyMs: ms, path: "ICMP"),
                       path: ms > 0 ? path : nil, at: now.addingTimeInterval(Double((index - times.count) * 5 + 3)))
        }, at: now, waiting: waiting, name: name))
    }

    let steady = [20, 21, 18, 26, 17, 16, 18, 25, 20, 18]
    func connected(_ net: NetworkSnapshot, _ history: LinkHistory? = nil, _ peer: PeerReadout = PeerReadout()) -> StatusReadout {
        StatusReadout(phase: .tunnel, detail: "192.168.49.1", network: net, history: history ?? link(), peer: peer)
    }
    func pairing(_ phase: Phase, _ detail: String = "", prompt: Session.Prompt = .expected, recovering: Bool = false) -> StatusReadout {
        StatusReadout(phase: phase, detail: detail, network: network(.unknown, recovering ? .offline : .stopped),
                      recovering: recovering, prompt: prompt)
    }
    let unchecked = connected(network(.unknown, .online))
    var checking = unchecked
    checking.network.checkingInternet = true
    let started = connected(network(.unknown, .unknown), LinkHistory())
    let good = network(.online, .online)
    var paused = link()
    paused.expire(at: 1000)
    var stale = connected(good, paused), staleDevice = connected(good, paused, device(steady))
    stale.silence = 14
    staleDevice.silence = 14
    let routes = text("Check the phone's Wi-Fi link and other VPN routes.", "휴대폰 Wi-Fi 연결과 다른 VPN 경로를 확인하세요.")
    var measured = pairing(.idle)
    measured.network = good
    measured.peer = device(steady)
    let longName = text("design-studio-workstation-seoul-second-floor-by-the-window", "서울 본사 2층 디자인 스튜디오 창가 쪽 공용 작업용 Mac Studio")
    var extremes = connected(good, link([1_400, 1_500, 1_400, 1_500], edit: {
        $0.replacingOccurrences(of: "\"active\":6", with: "\"active\":32768").replacingOccurrences(of: "\"tcp\":4", with: "\"tcp\":32001")
            .replacingOccurrences(of: "\"udp\":2", with: "\"udp\":767").replacingOccurrences(of: "\"pending\":2", with: "\"pending\":4096")
            .replacingOccurrences(of: "\"dns\":1", with: "\"dns\":1024").replacingOccurrences(of: "\"busy\":7", with: "\"busy\":1234567")
            .replacingOccurrences(of: "\"down\":", with: "\"down\":98765").replacingOccurrences(of: "\"up\":", with: "\"up\":98765")
    }), device([9_800, -1, 11_900], path: "DERP (custom-region-in-the-basement-1)", name: longName))
    extremes.network.downloadBps = 888_800_000
    extremes.network.uploadBps = 888_800_000
    return [
        ("connected", connected(good, link(), device(steady))),
        ("default", unchecked),
        ("phone", connected(good)),
        ("just-connected", started),
        ("checking", checking),
        ("slow-derp", connected(good, link(), device([181, 312, 207, 250, -1, 1021, 186, 225, 2504, 3128], path: "DERP (sin)"))),
        ("slow-mobile", connected(network(.online, .online, codes: [(204, 932), (204, 632)]), link([130]),
                                  device([101, 250, 469, -1, 523, 208, 264, 266, 273, -1]))),
        ("slow-phone", connected(good, link([80, 220, 340, 260, 410, 380, 290, 510, 460, 430]))),
        ("phone-missed", connected(good, link([14, 12, 13, 15, 12, 13, 16, 12, 13, 0]))),
        ("phone-silent", connected(good, link([14, 12, 13, 15, 12, 13, 16, 0, 0, 0]))),
        ("phone-silent-device", connected(good, link([14, 12, 13, 15, 12, 13, 16, 0, 0, 0]), device(steady))),
        ("no-reports", stale),
        ("no-reports-device", staleDevice),
        ("tailscale-broken", connected(network(.online, .offline))),
        ("internet-broken", connected(network(.offline, .unknown, codes: [(0, 4000), (0, 4000)]))),
        ("partial", connected(network(.degraded, .online, codes: [(204, 81), (0, 4000)]))),
        ("sign-in", connected(network(.captive, .unknown, codes: [(302, 40), (302, 52)]))),
        ("not-primary", connected(good, link(edit: { $0.replacingOccurrences(of: "\"primary\":true", with: "\"primary\":false") }))),
        ("no-tailscale", connected(network(.online, .missing))),
        ("tailscale-login", connected(network(.online, .needsLogin))),
        ("timeout", connected(good, link(), device(Array(steady.dropLast()) + [-1]))),
        ("timeouts", connected(good, link(), device([20, 21, -1, 18, 0, 26, 17, -1, -1, -1]))),
        ("waiting", connected(good, link(), device(steady, waiting: true))),
        ("unmeasured", connected(good, link(), device([0, 0, 0, 0]))),
        ("busy", connected(good, link(edit: { $0.replacingOccurrences(of: "\"active\":6", with: "\"active\":32021")
            .replacingOccurrences(of: "\"tcp\":4", with: "\"tcp\":32019") }), device(steady))),
        ("long-name", connected(good, link(), device([181, 312, 207, 250, -1, 1021, 186, 225, 2504, 3128], path: "DERP (sin)", name: longName))),
        ("extremes", extremes),
        ("reconnecting", pairing(.disconnected, lost, prompt: .unneeded, recovering: true)),
        ("reconnecting-long", pairing(.disconnected, missing, prompt: .unneeded, recovering: true)),
        ("reapproval", pairing(.approval, approval, prompt: .unneeded, recovering: true)),
        ("searching", pairing(.searching)),
        ("not-found", pairing(.searching, missing)),
        ("joining", pairing(.joining)),
        ("approval", pairing(.approval, approval)),
        ("new-phone", pairing(.approval, text("Phone identity changed. ", "휴대폰 식별자가 바뀌었습니다. ") + approval)),
        ("permission", pairing(.connecting, "192.168.49.1")),
        ("connecting", pairing(.connecting, "192.168.49.1", prompt: .possible)),
        ("no-approval", pairing(.disconnected, unanswered, prompt: .possible)),
        ("join-failed", pairing(.error, JoinError.joinFailed.message)),
        ("location", pairing(.error, JoinError.location.message)),
        ("denied", pairing(.error, refused)),
        ("routes", pairing(.disconnected, routes, prompt: .possible)),
        ("reconnecting-routes", pairing(.disconnected, routes, prompt: .unneeded, recovering: true)),
        ("admin", pairing(.error, text("Administrator access is required for All apps.", "모든 앱 연결에는 관리자 권한이 필요합니다."))),
        ("stopping", pairing(.stopping)),
        ("idle", pairing(.idle)),
        ("idle-measured", measured)
    ]
}

@MainActor
private final class FillView: NSView {
    var fill = NSColor.white
    override func draw(_ rect: NSRect) { fill.setFill(); bounds.fill() }
}

// Menu bar images tinted as macOS tints a template.
@MainActor
private final class BarSample: NSView {
    private let rows: [(NSImage, String)]

    init(_ values: [StatusReadout], names: [String], compact: Bool) {
        rows = values.enumerated().map { (BarArt.image($1.bar, compact: compact), names.isEmpty ? "" : names[$0]) }
        super.init(frame: NSRect(x: 0, y: 0, width: names.isEmpty ? 110 : 260, height: CGFloat(rows.count) * 26 + 4))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func draw(_ rect: NSRect) {
        for (index, row) in rows.enumerated() {
            let y = bounds.height - CGFloat(index + 1) * 26
            let frame = NSRect(x: 20, y: y + 2, width: row.0.size.width, height: row.0.size.height)
            guard let context = NSGraphicsContext.current?.cgContext else { return }
            context.beginTransparencyLayer(auxiliaryInfo: nil)
            row.0.draw(in: frame)
            NSColor.labelColor.withAlphaComponent(1).setFill()
            frame.fill(using: .sourceIn)
            context.endTransparencyLayer()
            (row.1 as NSString).draw(at: NSPoint(x: 120, y: y + 4), withAttributes: [
                .font: NSFont.systemFont(ofSize: 11), .foregroundColor: NSColor.secondaryLabelColor])
        }
    }
}

// The capsule at its computed place below a sample camera housing.
@MainActor
private final class HousingSample: NSView {
    private let housing = NSRect(x: 100, y: 62, width: 185, height: 38)

    init(_ value: StatusReadout) {
        super.init(frame: NSRect(x: 0, y: 0, width: 385, height: 100))
        let pill = PillView(frame: pillFrame(housing: housing, content: BarArt.contentWidth(value.bar)))
        pill.update(value)
        addSubview(pill)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func draw(_ rect: NSRect) {
        NSColor.windowBackgroundColor.withAlphaComponent(0.6).setFill()
        NSRect(x: 0, y: 62, width: bounds.width, height: 38).fill()
        NSColor.black.setFill()
        NSBezierPath(roundedRect: housing.insetBy(dx: 0, dy: -12).offsetBy(dx: 0, dy: 12), xRadius: 10, yRadius: 10).fill()
    }
}
#endif
