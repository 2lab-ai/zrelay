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
}

struct PeerReadout {
    var device = text("Select a Tailscale device", "Tailscale 기기 선택")
    var bar = "—"
    var last = "—"
    var path = "—"
    var age = "—"
    var stats = "—"
    var loss = "—"
    var count = 0
    var latency: Int?
    var selected = false
    var pendingSlow = false
    var history: [PeerSample] = []

    init() {}

    init(_ sample: PeerSnapshot) {
        guard let peer = sample.peer else { return }
        selected = true
        device = sample.name ?? peer
        bar = sample.isStale || sample.barText.isEmpty ? "—" : sample.barText
        last = sample.isStale && sample.sampleCount > 0 ? text("Stale", "지난 결과") : sample.lastText
        latency = sample.latencyMs
        pendingSlow = sample.pendingSlow
        history = sample.history
        path = sample.isStale ? "—" : (sample.pathText == "Direct" ? text("Direct", "직접 연결") : sample.pathText)
        age = sample.ageText
        stats = sample.statsText
        loss = sample.lossText
        count = sample.sampleCount
    }
}

struct StatusReadout {
    let phase: Phase
    let subtitle: String
    let duration: TimeInterval?
    let network: NetworkSnapshot
    let history: LinkHistory
    let peer: PeerReadout
    let automatic: Bool

    var elapsed: String {
        guard let seconds = duration else { return "" }
        let total = max(0, Int(seconds))
        return String(format: "%02d:%02d:%02d", total / 3600, total / 60 % 60, total % 60)
    }

    var phone: String {
        guard let row = history.latest, row.phoneUs > 0 else { return "—" }
        return String(format: "%.1f ms", Double(row.phoneUs) / 1000)
    }

    var capacity: String {
        guard let row = history.latest else { return "—" }
        let high = row.active * 10 >= row.limit * 9
        return (high ? text("Near limit · ", "한도 임박 · ") : "") + "\(row.active) / \(row.limit)"
    }

    var bar: String {
        if peer.selected { return peer.bar }
        guard let row = history.latest, row.phoneUs > 0 else { return "—" }
        return row.phoneUs >= 100_000 ? String(format: "%.0f ms", Double(row.phoneUs) / 1000) : phone
    }

    var warning: String {
        if peer.pendingSlow { return "" }
        guard let ms = peer.selected ? peer.latency : history.latest.map({ $0.phoneUs / 1000 }) else { return "" }
        if ms >= 1000 { return "!!" }
        if ms >= 200 { return "!" }
        return ""
    }

    var advice: String {
        if network.tailscaleRecovery {
            return text("Tailscale disconnected. Reconnecting with the saved account…",
                        "Tailscale 연결이 끊겼습니다. 저장된 계정으로 다시 연결하는 중입니다…")
        }
        if peer.pendingSlow {
            return text("Waiting for the current ping. This attempt is still in progress.",
                        "현재 ping 응답을 기다리고 있습니다. 아직 측정 중입니다.")
        }
        if let row = history.latest, row.active * 10 >= row.limit * 9 {
            return text("Near the connection limit. Pause busy apps and check again.",
                        "연결 한도에 가깝습니다. 통신량이 많은 앱을 멈추고 다시 확인하세요.")
        }
        if let row = history.latest, row.phoneUs >= 200_000 {
            return text("Phone response is slow. Check the Wi-Fi link and phone power settings.",
                        "휴대전화 응답이 느립니다. Wi-Fi 연결과 휴대전화 절전 설정을 확인하세요.")
        }
        if let ms = peer.latency, ms >= 200 {
            return peer.path.contains("DERP") ?
                text("Peer ping is slow via DERP. Check whether a direct path is available.",
                     "DERP를 경유하는 기기 ping이 느립니다. 직접 연결이 가능한지 확인하세요.") :
                text("Peer ping is slow. Check the other device and compare another peer.",
                     "기기 ping이 느립니다. 상대 기기 상태와 다른 기기의 ping을 비교하세요.")
        }
        if peer.selected && peer.latency == nil && peer.count > 0 {
            return text("No fresh peer reply. Check the device and refresh.", "새 기기 응답이 없습니다. 상대 기기를 확인한 뒤 새로 고침하세요.")
        }
        if network.tailscale == .needsLogin {
            return text("Check Tailscale authorization on this Mac.", "이 Mac의 Tailscale 인증 상태를 확인하세요.")
        }
        if network.internet == .captive {
            return text("Check whether this Wi-Fi needs sign-in.", "Wi-Fi 로그인이 필요한지 확인하세요.")
        }
        if network.internet == .offline || network.internet == .degraded {
            return text("Check the phone’s data connection, then refresh.", "휴대전화의 데이터 연결을 확인한 뒤 새로 고침하세요.")
        }
        if network.internet == .unknown {
            return text("Refresh to check internet access.", "새로 고침으로 인터넷 연결을 확인하세요.")
        }
        return text("Compare phone response time with peer ping to locate delays.",
                    "휴대전화 왕복 시간과 기기 ping을 비교해 지연 구간을 확인하세요.")
    }

    var summary: String {
        let active = peer.selected ? text("Peer ping ", "기기 ping ") + peer.device + " " + peer.last :
            text("Phone RTT ", "휴대전화 왕복 ") + phone
        let speed = warning == "!!" ? text("Very slow", "매우 느림") :
            (warning == "!" ? text("Slow", "느림") : "")
        return ["zRelay", phase.title, phase.canPair || phase.failed ? subtitle : "", active, speed, peer.path, elapsed, text("Internet ", "인터넷 ") + network.internet.label,
         "Tailscale " + network.tailscale.label, text("Flows ", "연결 수 ") + capacity]
            .filter { !$0.isEmpty && $0 != "—" }.joined(separator: " · ")
    }
}

@MainActor
private final class StatusView: NSView {
    override var isFlipped: Bool { true }
}

// Each column is one actual peer attempt. Unknown and timeout columns have
// no height, so the chart never turns a missed sample into a fast reply.
@MainActor
private final class PingStrip: NSView {
    private let clock = DateFormatter()
    private(set) var samples: [PeerSample] = []
    override var isFlipped: Bool { true }

    func update(_ values: [PeerSample]) {
        guard samples.last?.at != values.last?.at || samples.count != values.count else { return }
        samples = values
        clock.dateFormat = "mm:ss"
        setAccessibilityElement(true)
        setAccessibilityRole(.image)
        setAccessibilityLabel(text("Peer ping history in milliseconds", "기기 ping 기록, 밀리초"))
        setAccessibilityValue(samples.map { clock.string(from: $0.at) + " " + reading($0) }.joined(separator: ", "))
        needsDisplay = true
    }

    private func reading(_ sample: PeerSample) -> String {
        switch sample.result {
        case .reply(let ms, _): return String(ms)
        case .loss: return text("Timeout", "시간 초과")
        case .unknown: return "?"
        }
    }

    override func draw(_ rect: NSRect) {
        let maxValue = max(1, samples.compactMap { sample -> Int? in
            if case .reply(let ms, _) = sample.result { return ms }
            return nil
        }.max() ?? 1)
        let width = bounds.width / 10
        let attrs: [NSAttributedString.Key: Any] = [
            .font: NSFont.monospacedDigitSystemFont(ofSize: 10, weight: .medium),
            .foregroundColor: NSColor.labelColor
        ]
        for (index, sample) in samples.enumerated() {
            let x = width * CGFloat(index)
            let center = x + width / 2
            let stamp = clock.string(from: sample.at)
            for (str, y) in [(reading(sample), CGFloat(0)), (stamp, CGFloat(40))] {
                let size = (str as NSString).size(withAttributes: attrs)
                (str as NSString).draw(at: NSPoint(x: center - size.width / 2, y: y), withAttributes: attrs)
            }
            NSColor.separatorColor.setFill()
            NSRect(x: x + 3, y: 37, width: width - 6, height: 1).fill()
            if case .reply(let ms, _) = sample.result {
                let h = max(1, round(21 * CGFloat(ms) / CGFloat(maxValue)))
                NSColor.labelColor.setFill()
                NSRect(x: center - 6, y: 37 - h, width: 12, height: h).fill()
            }
        }
    }
}

@MainActor
final class NetworkPanel {
    let view: NSView
    private let detail: Bool
    private let clock = DateFormatter()
    private var key = ""
    private var barImage: NSImage?
    private let hero = NSView()
    private let internetSurface = NSView()
    private let tailscaleSurface = NSView()
    private let phase = NSTextField(labelWithString: "")
    private let subtitle = NSTextField(wrappingLabelWithString: "")
    private let peerDivider = NSBox()
    private let elapsed = NSTextField(labelWithString: "")
    private let internet = NSTextField(labelWithString: "")
    private let tailscale = NSTextField(labelWithString: "")
    private let internetTime = NSTextField(labelWithString: "")
    private let tailscaleTime = NSTextField(labelWithString: "")
    private let internetIcon = NSImageView()
    private let tailscaleIcon = NSImageView()
    private let device = NSTextField(labelWithString: "")
    private let ping = NSTextField(labelWithString: "")
    private let path = NSTextField(labelWithString: "")
    private let stats = NSTextField(labelWithString: "")
    private let loss = NSTextField(labelWithString: "")
    private let count = NSTextField(labelWithString: "")
    private let phone = NSTextField(labelWithString: "")
    private let flows = NSTextField(labelWithString: "")
    private let rateSource = NSTextField(labelWithString: "")
    private let down = NSTextField(labelWithString: "")
    private let up = NSTextField(labelWithString: "")
    private let route = NSTextField(labelWithString: "")
    private let queues = NSTextField(labelWithString: "")
    private let protocolCounts = NSTextField(labelWithString: "")
    private let totals = NSTextField(labelWithString: "")
    private let interfaces = NSTextField(labelWithString: "")
    private let policy = NSTextField(labelWithString: "")
    private let advice = NSTextField(labelWithString: "")
    private let historyTitle = NSTextField(labelWithString: "")
    private let history = PingStrip()
    var hasPingHistory: Bool { !history.samples.isEmpty }
    private let tests = NSTextField(labelWithString: "")

    init(detail: Bool = false) {
        self.detail = detail
        let width: CGFloat = detail ? 530 : 368
        // The repositioned diagnostics rows need a real canvas. Keep the
        // compact card tall enough for throughput and the detail window tall
        // enough for freshness explanations without clipping at the bottom.
        view = StatusView(frame: NSRect(x: 0, y: 0, width: width, height: detail ? 820 : 410))
        clock.dateFormat = "HH:mm:ss"
        view.setAccessibilityRole(.group)
        view.setAccessibilityLabel(text("zRelay network status", "zRelay 네트워크 상태"))
        let left: CGFloat = detail ? 24 : 16
        let right = width - left
        let full = right - left
        let half = (full - 12) / 2

        func surface(_ surface: NSView, _ frame: NSRect, _ radius: CGFloat = 10) {
            surface.frame = frame
            surface.wantsLayer = true
            surface.layer?.backgroundColor = NSColor.controlBackgroundColor.withAlphaComponent(0.72).cgColor
            surface.layer?.cornerRadius = radius
            surface.layer?.borderWidth = 1
            surface.layer?.borderColor = NSColor.separatorColor.withAlphaComponent(0.45).cgColor
            view.addSubview(surface, positioned: .below, relativeTo: nil)
        }

        let heroHeight: CGFloat = detail ? 116 : 96
        hero.frame = NSRect(x: left, y: detail ? 16 : 12, width: full, height: heroHeight)
        hero.wantsLayer = true
        hero.layer?.backgroundColor = NSColor(calibratedWhite: 0.11, alpha: 1).cgColor
        hero.layer?.cornerRadius = 12
        view.addSubview(hero)

        func place(_ field: NSTextField, _ x: CGFloat, _ y: CGFloat, _ w: CGFloat,
                   _ point: CGFloat = 12, _ weight: NSFont.Weight = .regular,
                   right: Bool = false, digits: Bool = false, subtle: Bool = false) {
            field.frame = NSRect(x: x, y: y, width: w, height: ceil(point * 1.4 + 2))
            field.font = digits ? .monospacedDigitSystemFont(ofSize: point, weight: weight) :
                .systemFont(ofSize: point, weight: weight)
            field.textColor = subtle ? .secondaryLabelColor : .labelColor
            field.alignment = right ? .right : .left
            field.lineBreakMode = .byTruncatingTail
            view.addSubview(field)
        }

        func caption(_ value: String, _ x: CGFloat, _ y: CGFloat, _ w: CGFloat) {
            place(NSTextField(labelWithString: value), x, y, w, 12, .medium)
        }

        func rule(_ y: CGFloat, _ existing: NSBox? = nil) {
            let line = existing ?? NSBox()
            line.frame = NSRect(x: left, y: y, width: full, height: 1)
            line.boxType = .separator
            view.addSubview(line)
        }

        let heroY = hero.frame.minY
        place(phase, left + 16, heroY + 16, full - 108, 16, .semibold)
        phase.textColor = .white
        place(elapsed, right - 86, heroY + 18, 70, 12, right: true, digits: true)
        elapsed.textColor = NSColor.white.withAlphaComponent(0.72)
        place(subtitle, left + 16, heroY + 45, full - 32, 12)
        subtitle.textColor = NSColor.white.withAlphaComponent(0.78)
        subtitle.lineBreakMode = .byWordWrapping
        subtitle.maximumNumberOfLines = 0
        rule(hero.frame.maxY + 12, peerDivider)

        let metricY = hero.frame.maxY + 27
        place(device, left, metricY, full - 126, 14, .semibold)
        place(ping, right - 126, metricY - 5, 126, 22, .bold, right: true, digits: true)
        place(path, left, metricY + 24, full, 12, .medium, subtle: true)
        place(stats, left, metricY + 44, full - 108, 12, digits: true)
        place(count, right - 100, metricY + 44, 100, 12, right: true, digits: true, subtle: true)
        place(loss, left, metricY + 64, full, 12, digits: true, subtle: true)
        let statusY = metricY + 92
        let cardWidth = (full - 12) / 2
        surface(internetSurface, NSRect(x: left, y: statusY, width: cardWidth, height: 48))
        surface(tailscaleSurface, NSRect(x: left + cardWidth + 12, y: statusY, width: cardWidth, height: 48))

        for (title, icon, state, time, y) in [
            (text("Internet", "인터넷"), internetIcon, internet, internetTime, statusY + 8),
            ("Tailscale", tailscaleIcon, tailscale, tailscaleTime, statusY + 8)
        ] {
            let cardX = state === internet ? left : left + cardWidth + 12
            icon.frame = NSRect(x: cardX + 10, y: y + 1, width: 16, height: 16)
            icon.setAccessibilityElement(false)
            icon.contentTintColor = .secondaryLabelColor
            view.addSubview(icon)
            place(state, cardX + 32, y, cardWidth - 44, 12, .medium)
            state.toolTip = title
            place(time, cardX + 10, y + 20, cardWidth - 20, 10, right: true, digits: true, subtle: true)
        }
        place(policy, left, statusY + 57, full, 11, subtle: true)
        rule(statusY + 80)
        place(phone, left, statusY + 91, 166, 12, digits: true)
        place(flows, left + 166, statusY + 91, full - 166, 12, right: true, digits: true)
        place(rateSource, left, statusY + 112, full, 12, .medium, subtle: true)
        place(down, left, statusY + 134, half, 15, .semibold, digits: true)
        place(up, right - half, statusY + 134, half, 15, .semibold, digits: true)

        guard detail else { return }
        let detailY = statusY + 174
        rule(detailY)
        place(route, left, detailY + 14, full, 13, .medium)
        place(queues, left, detailY + 37, full, 12, digits: true)
        place(protocolCounts, left, detailY + 57, full, 12, digits: true)
        place(totals, left, detailY + 77, full, 12, digits: true)
        place(interfaces, left, detailY + 97, full, 12, digits: true)
        rule(detailY + 130)
        place(advice, left, detailY + 140, full, 12, .semibold)
        place(historyTitle, left, detailY + 165, full, 12, .medium)
        history.frame = NSRect(x: left, y: detailY + 186, width: full, height: 55)
        view.addSubview(history)
        rule(detailY + 249)
        place(tests, left, detailY + 259, full, 12, .medium, digits: true)
        let explanation = NSTextField(wrappingLabelWithString: text(
            "Both HTTPS sites must return 204. Redirects may indicate Wi-Fi sign-in. Internet results expire after 45 s and local Tailscale status after 25 s.\nPeer ping uses ICMP. A separate check identifies the route. Peer data expires after 35 s and signed phone responses after 9 s. A dash means no fresh result.\nRates use tunnel bytes or all Mac Wi-Fi and Ethernet traffic, as labeled.",
            "두 곳 모두 HTTPS 204가 와야 정상입니다. 리디렉션은 Wi-Fi 로그인이 필요하다는 신호일 수 있습니다. 인터넷은 45초, 이 Mac의 Tailscale 상태는 25초 뒤 만료됩니다.\n기기 ping은 ICMP로, 경로는 별도로 확인합니다. 기기 응답은 35초, 서명된 휴대전화 응답은 9초 뒤 만료됩니다. 대시는 새 결과가 없다는 뜻입니다.\n표시된 속도는 터널 또는 Mac의 Wi-Fi와 이더넷 전체 통신량 기준입니다."))
        explanation.font = .systemFont(ofSize: 12)
        explanation.frame = NSRect(x: left, y: detailY + 283, width: full, height: 89)
        view.addSubview(explanation)
    }

    static func rate(_ bytes: Double?) -> String {
        guard var value = bytes, value.isFinite, value >= 0 else { return "—" }
        let units = ["B", "KB", "MB", "GB", "TB"]
        var i = 0
        while value >= 999.5 && i + 1 < units.count { value /= 1000; i += 1 }
        return String(format: i > 0 && value < 99.95 ? "%.1f" : "%.0f", value) + " " + units[i] + "/s"
    }

    // Keep the menu height stable while allowing the full key, IP and
    // recovery instructions to wrap. Only hide lower rows that no longer fit.
    private func layoutStatus() {
        let available = NSRect(x: 0, y: 0, width: subtitle.frame.width, height: 52)
        let height = ceil(subtitle.cell?.cellSize(forBounds: available).height ?? 19)
        let expanded = height > 19
        subtitle.frame.size.height = min(34, max(19, height))
        subtitle.textColor = NSColor.white.withAlphaComponent(expanded ? 0.96 : 0.78)
        let divider = subtitle.frame.maxY + 6
        peerDivider.frame.origin.y = divider
        peerDivider.isHidden = true
    }

    func update(_ value: StatusReadout) {
        let net = value.network
        let peer = value.peer
        let row = value.history.latest
        phase.stringValue = "zRelay · " + value.phase.title
        elapsed.stringValue = value.elapsed
        elapsed.setAccessibilityLabel(text("Connected for ", "연결 시간 ") + value.elapsed)
        if subtitle.stringValue != value.subtitle {
            subtitle.stringValue = value.subtitle
            subtitle.toolTip = value.subtitle
            layoutStatus()
        }
        device.stringValue = peer.selected ? peer.device : text("Phone RTT", "휴대전화 왕복 시간")
        device.toolTip = device.stringValue
        ping.stringValue = peer.selected ? peer.last : value.phone
        ping.setAccessibilityLabel((peer.selected ? text("Peer ping ", "기기 ping ") :
            text("Phone RTT ", "휴대전화 왕복 시간 ")) + ping.stringValue)
        let last = value.history.date.map(clock.string(from:)) ?? "—"
        let severity = value.warning == "!!" ? text("Very slow · ", "매우 느림 · ") :
            (value.warning == "!" ? text("Slow · ", "느림 · ") : "")
        path.stringValue = peer.selected ? severity + "ICMP · " + peer.path + " · " + peer.age :
            (row == nil ? text("Connect All apps to measure phone response time.", "모든 앱으로 연결하면 휴대전화 왕복 시간을 측정합니다.") :
             severity + text("Signed response · ", "서명 응답 · ") + last)
        if peer.pendingSlow { path.stringValue = text("ICMP · Waiting for reply…", "ICMP · 응답 대기 중…") }
        stats.stringValue = peer.selected ? peer.stats : text("No Tailscale device selected", "선택한 Tailscale 기기 없음")
        loss.stringValue = peer.selected ? peer.loss : text("Choose a device to see its ping.", "기기를 선택하면 ping이 표시됩니다.")
        count.stringValue = peer.selected ? text("\(peer.count) samples", "표본 \(peer.count)개") : ""
        for (field, time, icon, state, date) in [
            (internet, internetTime, internetIcon, net.internet, net.lastInternet),
            (tailscale, tailscaleTime, tailscaleIcon, net.tailscale, net.lastTailscale)
        ] {
            field.stringValue = state == net.tailscale && net.tailscaleRecovery ?
                text("Reconnecting…", "다시 연결 중…") : state.label
            time.stringValue = date.map(clock.string(from:)) ?? "—"
            time.setAccessibilityLabel(text("Last check ", "마지막 확인 ") + time.stringValue)
            let name = state.mark + ".circle.fill"
            if icon.identifier?.rawValue != name {
                icon.image = NSImage(systemSymbolName: name, accessibilityDescription: nil)
                icon.identifier = NSUserInterfaceItemIdentifier(name)
            }
        }
        policy.stringValue = value.automatic ?
            text("HTTPS every 30 s · Local status every 15 s", "HTTPS 30초마다 · 로컬 상태 15초마다") :
            text("Manual HTTPS check · Local status every 15 s", "HTTPS 수동 확인 · 로컬 상태 15초마다")
        phone.stringValue = peer.selected ? text("Phone RTT  ", "휴대전화 왕복  ") + value.phone :
            text("Relay  ", "중계  ") + (row.map { $0.via == "mux" ? text("Multiplexed", "다중화") : text("Direct", "개별 연결") } ?? "—")
        flows.stringValue = (value.capacity.contains("·") ? "" : text("Flows  ", "연결 수  ")) + value.capacity
        let relay = value.phase == .tunnel
        let physical = net.interface ?? "—"
        let link = row.flatMap { $0.link.isEmpty ? nil : $0.link } ?? physical
        rateSource.stringValue = relay ? text("zRelay tunnel · ", "zRelay 터널 · ") + link + " · " + last :
            text("Mac total · ", "Mac 전체 · ") + physical
        rateSource.toolTip = rateSource.stringValue
        down.stringValue = "↓  " + Self.rate(relay ? value.history.download : net.downloadBps)
        up.stringValue = "↑  " + Self.rate(relay ? value.history.upload : net.uploadBps)
        down.setAccessibilityLabel(text("Download ", "다운로드 ") + down.stringValue)
        up.setAccessibilityLabel(text("Upload ", "업로드 ") + up.stringValue)
        guard detail else { return }
        historyTitle.stringValue = peer.selected ?
            text("Peer ping · ms · Last 10 attempts", "기기 ping · 밀리초 · 최근 10회") :
            text("Select a Tailscale device to start the 5-second ping history.", "Tailscale 기기를 선택하면 5초마다 ping을 측정합니다.")
        history.update(peer.history)
        let observations = net.internetChecks
        func site(_ label: String, _ index: Int) -> String {
            guard observations.indices.contains(index) else {
                return label + " " + text("Unchecked", "확인 전")
            }
            let result = observations[index]
            let status = result.code == 0 ? text("No reply", "응답 없음") : "HTTP " + String(result.code)
            return label + "  " + status + " · " + String(result.elapsedMs) + " ms"
        }
        tests.stringValue = site("Google", 0) + "     " + site("Cloudflare", 1)
        advice.stringValue = value.advice
        advice.toolTip = value.advice
        interfaces.stringValue = text("Mac total", "Mac 전체") + " · \(physical)    ↓ " +
            Self.rate(net.downloadBps) + "    ↑ " + Self.rate(net.uploadBps)
        guard let row = row else {
            route.stringValue = relay ? text("Waiting for fresh tunnel counters", "새 터널 측정값 대기 중") :
                text("All apps tunnel inactive", "모든 앱 터널 비활성")
            for field in [queues, protocolCounts, totals] { field.stringValue = "" }
            return
        }
        let mode = row.via == "mux" ? text("Multiplexed", "다중화") : text("Direct streams", "개별 연결")
        let routeMode = row.primary ? text("Temporary IPv4 default", "임시 IPv4 기본 경로") :
            text("Standard routing", "표준 경로")
        let tunnel = row.iface.isEmpty ? "—" : row.iface
        route.stringValue = "\(tunnel) → \(link) · \(mode) · \(routeMode)"
        queues.stringValue = text("Pending \(row.pending) · DNS \(row.dns) · Admission deferrals \(row.busy)",
                                  "대기 \(row.pending) · DNS \(row.dns) · 진입 지연 \(row.busy)회")
        let tcp = row.tcp.map(String.init) ?? "—", udp = row.udp.map(String.init) ?? "—"
        let shared = row.udpShared.map { $0 ? text("shared", "공유") : text("separate", "개별") } ?? "—"
        protocolCounts.stringValue = "TCP \(tcp) · UDP \(udp) (\(shared)) · " + text("Wi-Fi carriers \(row.lanes)", "Wi-Fi 전송 연결 \(row.lanes)")
        totals.stringValue = text("Tunnel session", "터널 세션") + "    ↓ \(row.down) B    ↑ \(row.up) B"
    }

    // Keep width stable as pings fluctuate. The template adapts to the menu bar.
    func image(_ value: StatusReadout) -> NSImage {
        let symbols = [value.phase.symbol, "globe", value.network.internet.mark + ".circle.fill",
                       "t.circle", value.network.tailscale.mark + ".circle.fill"]
        let reading = value.warning.isEmpty ? value.bar : value.warning + " " + value.bar
        let cacheKey = (symbols + [reading]).joined(separator: "|")
        if cacheKey == key, let image = barImage { return image }
        // The menu-bar item is deliberately icon-only. The popover and the
        // notch-safe fallback carry the readable metric and full status text.
        let image = NSImage(size: NSSize(width: 18, height: 18))
        image.lockFocus()
        let symbol = value.warning.isEmpty ? value.phase.symbol : "exclamationmark.circle.fill"
        if let glyph = NSImage(systemSymbolName: symbol, accessibilityDescription: value.phase.title)?
            .withSymbolConfiguration(.init(pointSize: 17, weight: .semibold)) {
            glyph.draw(in: NSRect(x: 1, y: 1, width: 16, height: 16))
        }
        image.unlockFocus()
        image.isTemplate = true
        key = cacheKey
        barImage = image
        return image
    }

    static func selfTest() {
        precondition(rate(nil) == "—" && rate(.infinity) == "—" && rate(-1) == "—")
        precondition(rate(0) == "0 B/s" && rate(999) == "999 B/s")
        precondition(rate(1000) == "1.0 KB/s" && rate(1_000_000) == "1.0 MB/s")
    }
}
