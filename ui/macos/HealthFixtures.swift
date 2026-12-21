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
    let background: NSColor = dark ? .black : .white
    let ink: NSColor = dark ? .white : .black
    let suffix = language + (dark ? "-dark" : "-light")

    func save(_ rep: NSBitmapImageRep, _ file: String) {
        let data = rep.representation(using: .png, properties: [:])!
        try! data.write(to: out.appendingPathComponent(file + "-" + suffix + ".png"))
    }

    func renderView(_ view: NSView, _ file: String) {
        let window = NSWindow(contentRect: view.bounds, styleMask: [.borderless],
                              backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.backgroundColor = background
        let host = NSView(frame: view.bounds)
        host.wantsLayer = true
        host.layer?.backgroundColor = background.cgColor
        host.addSubview(view)
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        host.displayIfNeeded()
        guard let bitmap = host.bitmapImageRepForCachingDisplay(in: host.bounds) else {
            fatalError("Could not create an AppKit panel bitmap")
        }
        host.cacheDisplay(in: host.bounds, to: bitmap)
        save(bitmap, file)
        window.close()
    }

    // Use the real menu's panel, visible actions, icons and enabled states.
    // AppKit's native popup is not opened in an offline fixture.
    func renderMenu(_ menu: NSMenu, _ name: String) {
        let items = menu.items.filter { !$0.isHidden }
        func height(_ item: NSMenuItem) -> CGFloat {
            item.view?.frame.height ?? (item.isSeparatorItem ? 9 : 24)
        }
        let total = items.reduce(CGFloat(6)) { $0 + height($1) }
        let view = NSView(frame: NSRect(x: 0, y: 0, width: 368, height: total))
        var y = total
        for item in items {
            y -= height(item)
            if let panel = item.view {
                let host = NSView(frame: NSRect(x: 0, y: y, width: panel.frame.width, height: panel.frame.height))
                item.view = nil
                host.addSubview(panel)
                panel.setFrameOrigin(.zero)
                view.addSubview(host)
            } else if item.isSeparatorItem {
                let rule = NSBox(frame: NSRect(x: 16, y: y + 4, width: 336, height: 1))
                rule.boxType = .separator
                view.addSubview(rule)
            } else {
                let icon = NSImageView(frame: NSRect(x: 16, y: y + 4, width: 16, height: 16))
                icon.image = item.image
                icon.contentTintColor = item.isEnabled ? .labelColor : .disabledControlTextColor
                view.addSubview(icon)
                let title = NSTextField(labelWithString: item.title)
                title.textColor = icon.contentTintColor
                title.font = NSFont.menuFont(ofSize: 13)
                title.frame = NSRect(x: 38, y: y + 2, width: 314, height: 19)
                view.addSubview(title)
            }
        }
        renderView(view, name)
    }

    appearance.performAsCurrentDrawingAppearance {
        let approval = text("Mac 12CD-3456-78EF · 192.168.49.212 · Check both on the phone and allow.",
                            "Mac 12CD-3456-78EF · 192.168.49.212 · 휴대전화에서 두 값을 확인하고 승인하세요.")
        let search = text(
            "Join the Wi-Fi shown on your phone. Check Local Network access if the phone is missing.",
            "휴대전화에 표시된 Wi-Fi에 연결하세요. 찾지 못하면 로컬 네트워크 권한을 확인하세요.")
        renderMenu(RelayApp().connectionMenu(search: search, failure: nil), "actions-first-connection")
        renderMenu(RelayApp().connectionMenu(search: search, failure: .joinFailed), "actions-join-failed")
        let pairing: [(String, Phase, String)] = [
            ("searching", .searching, search),
            ("join-failed", .error, JoinError.joinFailed.message),
            ("joining", .joining, ""),
            ("approval", .approval, approval),
            ("recovery", .approval, text("Phone identity changed. ", "휴대전화 식별자가 바뀌었습니다. ") + approval),
            ("denied", .error, text("Could not verify this phone's approval. Check the Mac code and IP on the phone, then retry.",
                                    "휴대전화 승인을 확인할 수 없습니다. 휴대전화에서 Mac 코드와 IP를 확인하고 다시 시도하세요.")),
            ("connecting", .connecting, "192.168.49.1")
        ]
        for (name, state, detail) in pairing {
            let readout = StatusReadout(phase: state, subtitle: state.subtitle(detail, primary: false),
                                        duration: nil, network: NetworkSnapshot(), history: LinkHistory(),
                                        peer: PeerReadout(), automatic: false)
            let card = NetworkPanel()
            card.update(readout)
            renderView(card.view, "menu-" + name)
            let info = NetworkPanel(detail: true)
            info.update(readout)
            renderView(info.view, "details-" + name)
        }
        renderView(QRScanner.previewView().view, "scan")
        for (file, prompt) in [("confirm-network", QRScanner.confirmation("DIRECT-xy-zRelay-demo")),
                               ("code", RelayApp.codePrompt(invalid: false).0),
                               ("invalid-code", RelayApp.codePrompt(invalid: true).0)] {
            prompt.window.appearance = appearance
            prompt.layout()
            let view = prompt.window.contentView!
            view.layoutSubtreeIfNeeded()
            let bitmap = view.bitmapImageRepForCachingDisplay(in: view.bounds)!
            view.cacheDisplay(in: view.bounds, to: bitmap)
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
            background.setFill()
            view.bounds.fill(using: .destinationOver)
            NSGraphicsContext.restoreGraphicsState()
            save(bitmap, file)
        }
        for scenario in ["connected", "slow", "unknown", "timeout", "waiting", "phone", "busy", "unmeasured"] {
            let unknown = scenario == "unknown"
            let slow = scenario == "slow"
            let now = Date(timeIntervalSince1970: 43_260)
            let phase: Phase = unknown ? .idle : .tunnel
            var network = NetworkSnapshot()
            network.interface = "en0"
            network.downloadBps = 1_300_000
            network.uploadBps = 213_542
            if !unknown {
                network.internet = slow ? .degraded : .online
                network.tailscale = .online
                network.lastInternet = Date(timeIntervalSince1970: 43_249)
                network.lastTailscale = Date(timeIntervalSince1970: 43_258)
                network.internetChecks = [WebObservation(code: 204, elapsedMs: 81),
                                          WebObservation(code: slow ? 0 : 204, elapsedMs: slow ? 4000 : 63)]
            }
            var history = LinkHistory()
            var peer = PeerReadout()
            if !unknown {
                history.record(LinkStats.parse(testStats)!, at: 0)
                var updated = testStats.replacingOccurrences(of: "5000", with: "3605000")
                    .replacingOccurrences(of: "\"up\":2000", with: "\"up\":332000")
                if scenario == "busy" {
                    updated = updated.replacingOccurrences(of: "\"active\":6", with: "\"active\":32021")
                        .replacingOccurrences(of: "\"tcp\":4", with: "\"tcp\":32019")
                }
                history.record(LinkStats.parse(updated)!, at: 3, date: now.addingTimeInterval(-1))
                if scenario != "phone" {
                    let times = slow ? [181, 312, 207, 250, -1, 1021, 186, 225, 2504, 3128] :
                        [20, 21, 18, 26, 17, 16, 18, 25, 20, scenario == "timeout" ? -1 : 18]
                    let rows = times.enumerated().map { index, ms in
                        PeerSample(result: ms < 0 ? .loss : .reply(latencyMs: ms, path: "ICMP"),
                                   path: ms < 0 ? nil : (slow ? "DERP (sin)" : "Direct"),
                                   at: now.addingTimeInterval(Double(index * 5 - 47)))
                    }
                    let attempts = scenario == "unmeasured" ? rows.map {
                        PeerSample(result: .unknown, path: nil, at: $0.at)
                    } : rows
                    peer = PeerReadout(PeerMonitor.preview(attempts, at: now, waiting: scenario == "waiting"))
                }
            }
            let value = StatusReadout(phase: phase, subtitle: phase.subtitle("", primary: true),
                                      duration: unknown ? nil : 3878, network: network,
                                      history: history, peer: peer, automatic: !unknown)
            let card = NetworkPanel()
            let details = NetworkPanel(detail: true)
            card.update(value)
            details.update(value)
            renderView(card.view, "menu-" + scenario)
            renderView(details.view, "details-" + scenario)
            let symbol = NSImageView(frame: NSRect(x: 0, y: 0, width: 159, height: 27))
            symbol.image = card.image(value)
            symbol.contentTintColor = ink
            symbol.imageScaling = .scaleNone
            renderView(symbol, "bar-" + scenario)
        }
    }
}
#endif
