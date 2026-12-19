#if NETWORK_FIXTURES
import AppKit

// Offline AppKit render gate. Only compiled in the separate fixture target.
// No status item, connect process, timer or network request is started.
@MainActor
func renderFixtures() {
    let out = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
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

    appearance.performAsCurrentDrawingAppearance {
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
