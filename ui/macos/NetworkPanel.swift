import AppKit

// The state of one hop. A symbol and a word always carry it. Color repeats it.
enum HopState {
    case good, attention, broken, waiting, unknown

    var mark: String {
        switch self {
        case .good: return "checkmark"
        case .attention: return "exclamationmark"
        case .broken: return "xmark"
        case .waiting: return "ellipsis"
        case .unknown: return "minus"
        }
    }

    var color: NSColor {
        switch self {
        case .good: return .systemGreen
        case .attention: return .systemOrange
        case .broken: return .systemRed
        case .waiting: return .systemBlue
        case .unknown: return .secondaryLabelColor
        }
    }
}

// Words around a name that people or networks chose. If the place is too
// small, only the name gets shorter. The words around it stay complete.
struct Phrase: Equatable {
    var before = ""
    var name = ""
    var after = ""

    init(_ words: String) { before = words }

    init(_ before: String, name: String, _ after: String = "") {
        self.before = before
        self.name = name
        self.after = after
    }

    var full: String { before + name + after }

    func fitting(_ width: CGFloat, _ font: NSFont) -> String {
        func fits(_ string: String) -> Bool { (string as NSString).size(withAttributes: [.font: font]).width <= width }
        guard !name.isEmpty, !fits(full) else { return full }
        var short = name
        while !short.isEmpty {
            short.removeLast()
            let string = before + short.trimmingCharacters(in: .whitespaces) + "…" + after
            if fits(string) { return string }
        }
        return before + "…" + after
    }
}

// One stop on the way out: the phone, the Internet, then Tailscale.
struct Hop {
    let symbol: String
    let title: Phrase
    var state: HopState
    var word: Phrase
    var value = "–"
    var age = ""
    // The line into this hop is interrupted.
    var cut = false

    var spoken: String { [title.full, word.full, value == "–" ? "" : value, age].filter { !$0.isEmpty }.joined(separator: " ") }
}

enum Reading: Equatable {
    case reply(Int), waiting, timeout, missing

    var number: String {
        switch self {
        case let .reply(ms) where ms >= 9950: return String(format: "%.0f", Double(ms) / 1000)
        case let .reply(ms) where ms >= 1000: return String(format: "%.1f", Double(ms) / 1000)
        case let .reply(ms): return String(ms)
        case .waiting: return ">3"
        case .timeout: return text("Timed out", "시간 초과")
        case .missing: return "–"
        }
    }

    var unit: String {
        switch self {
        case let .reply(ms): return ms >= 1000 ? "s" : "ms"
        case .waiting: return "s"
        case .timeout, .missing: return ""
        }
    }

    var label: String { unit.isEmpty ? number : number + " " + unit }

    static func pace(_ ms: Int) -> String? {
        if ms >= 1000 { return text("Very slow", "매우 느림") }
        return ms >= 200 ? text("Slow", "느림") : nil
    }
}

struct PeerReadout {
    var name = ""
    var selected = false
    var latency: Int?
    var pendingSlow = false
    var direct = false
    var relay: String?
    var history: [PeerSample] = []
    var fresh = false

    init() {}

    init(_ sample: PeerSnapshot) {
        guard let peer = sample.peer else { return }
        selected = true
        name = sample.name ?? peer
        latency = sample.latencyMs
        pendingSlow = sample.pendingSlow
        history = sample.history
        fresh = !sample.isStale && !sample.history.isEmpty
        direct = sample.path == "Direct"
        if !direct, let path = sample.path {
            relay = path.replacingOccurrences(of: "DERP", with: "").trimmingCharacters(in: CharacterSet(charactersIn: " ()"))
        }
    }

    // Timeouts at the end of the history. One can be chance, two are a break.
    var losses: Int { fresh ? history.reversed().prefix { $0.result == .loss }.count : 0 }
}

// The Mac code and address the user compares on the phone.
struct ApprovalRequest: Equatable {
    let notice, code, address: String

    init?(_ detail: String) {
        guard let match = detail.range(of: "[0-9A-F]{4}(-[0-9A-F]{4}){2}", options: .regularExpression),
              let ip = detail.range(of: "[0-9]{1,3}(\\.[0-9]{1,3}){3}", options: .regularExpression,
                                    range: match.upperBound..<detail.endIndex) else { return nil }
        code = String(detail[match])
        address = String(detail[ip])
        var before = String(detail[..<match.lowerBound])
        if before.hasSuffix("Mac ") { before.removeLast(4) }
        notice = before.trimmingCharacters(in: .whitespaces)
    }
}

// Everything the menu bar item, the menu and the details window show at one
// moment. The views only place these values.
struct StatusReadout {
    enum Issue {
        case phoneSilent, noReport, internetDown, signIn, tailscaleDown, deviceSilent, waiting, bypass
        case crowded, phoneSlow, deviceSlow, partial, login
    }

    static let phoneSymbol = "iphone", internetSymbol = "globe", tailscaleSymbol = "circle.grid.3x3.fill"

    var phase: Phase
    var detail = ""
    var network = NetworkSnapshot()
    var history = LinkHistory()
    var silence: TimeInterval = 0
    var peer = PeerReadout()
    var automatic = false
    var duration: TimeInterval?
    var outage: TimeInterval?
    var prompt = Session.Prompt.expected
    var step = 0
    var now = Date()

    var connected: Bool { phase == .tunnel }
    var recovering: Bool { outage != nil }
    var approval: ApprovalRequest? { phase == .approval ? ApprovalRequest(detail) : nil }
    var samples: [PeerSample] { peer.selected ? peer.history : history.replies }

    private func age(_ date: Date?) -> String {
        guard let date = date else { return "" }
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        return text("\(seconds)s ago", "\(seconds)초 전")
    }

    private var phoneMs: Int? {
        guard let row = history.latest, row.phoneUs > 0 else { return nil }
        return max(1, Int((Double(row.phoneUs) / 1000).rounded()))
    }

    // The rule for both the phone and a selected device: one missed check is a
    // reading, two in a row are a break.
    private var phoneSilent: Bool { connected && history.misses > 1 }

    // Reports also pause while Connect replaces a tunnel or its default route,
    // although the phone answers. That is neither healthy nor a silent phone.
    private var noReport: Bool { connected && !phoneSilent && silence >= LinkHistory.patience }

    // The device you selected comes first. Otherwise it is the phone.
    var reading: Reading {
        guard peer.selected else {
            if history.misses > 0 { return .timeout }
            return phoneMs.map { .reply($0) } ?? .missing
        }
        if peer.pendingSlow { return .waiting }
        if let ms = peer.latency { return .reply(ms) }
        return peer.losses > 0 ? .timeout : .missing
    }

    var readingSource: Phrase {
        peer.selected ? Phrase(text("To ", ""), name: peer.name, text("", "까지 왕복")) :
            Phrase(text("To your phone", "휴대폰까지 왕복"))
    }

    // MARK: hops

    var hops: [Hop] { [phoneHop, internetHop, tailscaleHop] }

    private var phoneHop: Hop {
        func hop(_ state: HopState, _ word: String) -> Hop {
            Hop(symbol: Self.phoneSymbol, title: Phrase(text("Phone", "휴대폰")), state: state, word: Phrase(word))
        }
        func retry() -> Hop {
            var row = hop(.waiting, text("Reconnecting", "다시 연결 중"))
            row.cut = true
            return row
        }
        switch phase {
        case .tunnel:
            if noReport {
                var row = hop(.waiting, text("Checking", "확인 중"))
                row.age = age(history.lastReply)
                return row
            }
            if history.misses > 0 {
                var row = phoneSilent ? hop(.broken, text("Not replying", "응답 없음")) :
                    hop(.attention, Reading.timeout.label)
                row.age = age(history.lastReply)
                return row
            }
            guard let ms = phoneMs else { return hop(.waiting, text("Waiting for a reply", "응답 확인 중")) }
            var row = hop(ms >= 200 ? .attention : .good, Reading.pace(ms) ?? text("Connected", "연결됨"))
            row.value = Reading.reply(ms).label
            row.age = age(history.date)
            return row
        case .browser: return hop(.good, text("Browser only", "브라우저만 연결됨"))
        case .idle, .stopping: return hop(.unknown, text("Not connected", "연결 안 됨"))
        case .joining: return hop(.waiting, text("Joining Wi-Fi", "Wi-Fi 연결 중"))
        case .searching: return recovering ? retry() : hop(.waiting, text("Looking", "찾는 중"))
        case .approval: return hop(.waiting, text("Waiting for approval", "승인 대기 중"))
        case .connecting: return recovering ? retry() : hop(.waiting, text("Connecting", "연결 중"))
        case .disconnected: return recovering ? retry() : hop(.waiting, text("Trying again", "다시 시도 중"))
        case .error, .fatal: return hop(.broken, text("Not connected", "연결 안 됨"))
        }
    }

    var reachesPhone: Bool { connected && !phoneSilent && !noReport }

    // Outside the tunnel the checks describe the Mac's other connection.
    private func placed(_ word: String) -> String {
        connected ? word : word + text(" · without zRelay", " · zRelay 없이")
    }

    // The phone is the place to look while it does not answer, not the hops
    // behind it. What they showed came over a path that is not there now.
    private func behind(_ hop: Hop) -> Hop {
        guard !reachesPhone else { return hop }
        var row = hop
        if connected {
            if [.good, .attention, .broken].contains(row.state) { row.word.before = text("Earlier: ", "이전: ") + row.word.before }
            row.state = .unknown
        } else if row.state == .broken || row.state == .attention {
            row.state = .unknown
        }
        return row
    }

    private var internetHop: Hop {
        func hop(_ state: HopState, _ word: String) -> Hop {
            behind(Hop(symbol: Self.internetSymbol, title: Phrase(text("Internet", "인터넷")), state: state, word: Phrase(word),
                       value: network.internetChecks.filter { $0.code == 204 }.map { $0.elapsedMs }.min()
                           .map { Reading.reply(max(1, $0)).label } ?? "–",
                       age: age(network.lastInternet)))
        }
        if network.checkingInternet && network.lastInternet == nil {
            return hop(.waiting, text("Checking", "확인 중"))
        }
        switch network.internet {
        case .online: return hop(.good, placed(text("Connected", "연결됨")))
        case .degraded: return hop(.attention, text("Partly working", "일부만 응답"))
        case .captive: return hop(.attention, text("Sign-in needed", "로그인 필요"))
        case .offline: return hop(.broken, text("No reply", "응답 없음"))
        default: return hop(.unknown, text("Not checked", "확인 전"))
        }
    }

    private var tailscaleHop: Hop {
        func row(_ state: HopState, _ word: Phrase, value: String = "–", at date: Date?) -> Hop {
            behind(Hop(symbol: Self.tailscaleSymbol, title: peer.selected ? Phrase("Tailscale · ", name: peer.name) : Phrase("Tailscale"),
                       state: state, word: word, value: value, age: age(date)))
        }
        func hop(_ state: HopState, _ word: String, value: String = "–", at date: Date?) -> Hop {
            row(state, Phrase(word), value: value, at: date)
        }
        let checked = network.lastTailscale
        switch network.tailscale {
        case .offline: return hop(.broken, text("Offline", "연결 끊김"), at: checked)
        case .stopped: return hop(peer.selected ? .broken : .unknown, text("Off", "꺼짐"), at: checked)
        case .needsLogin: return hop(peer.selected ? .broken : .attention, text("Sign-in needed", "로그인 필요"), at: checked)
        case .missing: return hop(.unknown, text("Not found", "찾지 못함"), at: checked)
        default: break
        }
        if peer.selected {
            let last = peer.history.last?.at
            switch reading {
            case let .reply(ms):
                var word = Phrase(Reading.pace(ms) ?? text("Connected", "연결됨"))
                if let relay = peer.relay {
                    word = Phrase(word.full + text(" · via DERP ", " · DERP "), name: relay, text("", " 경유"))
                } else if peer.direct {
                    word.before += text(" · direct", " · 직접 연결")
                }
                return row(ms >= 200 ? .attention : .good, word, value: reading.label, at: last)
            case .waiting: return hop(.waiting, text("Waiting for a reply", "응답 기다리는 중"), value: reading.label, at: nil)
            case .timeout:
                return hop(peer.losses > 1 ? .broken : .attention, peer.losses > 1 ? text("Device not replying", "기기 응답 없음") :
                           reading.label, at: last)
            case .missing:
                return peer.fresh ? hop(.unknown, text("No result", "측정 결과 없음"), at: last) :
                    hop(.waiting, text("Checking", "확인 중"), at: nil)
            }
        }
        switch network.tailscale {
        case .online where connected && history.latest?.primary == false:
            return hop(.attention, text("May not use the phone", "다른 망을 쓸 수 있음"), at: checked)
        case .online: return hop(.good, placed(text("Connected", "연결됨")), at: checked)
        case .degraded: return hop(.attention, text("Has a warning", "경고 있음"), at: checked)
        default: return hop(.waiting, text("Checking", "확인 중"), at: checked)
        }
    }

    // MARK: verdict

    var crowded: Bool { history.latest.map { $0.active * 10 >= $0.limit * 9 } ?? false }

    // The first problem on the way out decides the title and the advice.
    var issue: Issue? {
        guard connected else { return nil }
        if phoneSilent { return .phoneSilent }
        if noReport { return .noReport }
        if network.internet == .offline { return .internetDown }
        if network.internet == .captive { return .signIn }
        if network.tailscale == .offline || (peer.selected && [.stopped, .needsLogin].contains(network.tailscale)) {
            return .tailscaleDown
        }
        if peer.losses > 1 { return .deviceSilent }
        if peer.pendingSlow { return .waiting }
        if history.latest?.primary == false, network.tailscale != .missing, network.tailscale != .stopped { return .bypass }
        if crowded { return .crowded }
        if let ms = phoneMs, ms >= 200 { return .phoneSlow }
        if let ms = peer.latency, ms >= 200 { return .deviceSlow }
        if network.internet == .degraded { return .partial }
        return network.tailscale == .needsLogin ? .login : nil
    }

    var state: HopState {
        switch phase {
        case .idle, .stopping: return .unknown
        case .error, .fatal: return .broken
        case .browser: return .good
        case .tunnel: break
        default: return .waiting
        }
        switch issue {
        case nil: return .good
        case .phoneSilent, .internetDown, .tailscaleDown, .deviceSilent: return .broken
        case .noReport: return .waiting
        default: return .attention
        }
    }

    // Building the connection again can help with a break or a slow path.
    var suggestsRetry: Bool {
        switch issue {
        // Tailscale that is off or signed out needs the user, not a retry.
        case .tailscaleDown: return network.tailscale == .offline
        case .phoneSilent, .internetDown, .deviceSilent, .phoneSlow, .deviceSlow, .waiting: return true
        default: return false
        }
    }

    static let reconnecting = text("Reconnecting…", "다시 연결 중…")

    var title: String {
        if recovering && phase != .approval { return Self.reconnecting }
        switch issue {
        case .phoneSilent: return text("Phone is not replying", "휴대폰 응답 없음")
        case .noReport: return text("Checking the connection…", "연결 확인 중…")
        case .internetDown: return text("Internet is not replying", "인터넷 응답 없음")
        case .signIn: return text("Internet needs sign-in", "인터넷 로그인 필요")
        case .tailscaleDown: return text("Tailscale is not connected", "Tailscale 연결 끊김")
        case .deviceSilent: return text("Device is not replying", "기기 응답 없음")
        case .phoneSlow, .deviceSlow, .waiting: return text("Connected · Slow", "연결됨 · 느림")
        default: return phase.title
        }
    }

    var note: String {
        if let request = approval {
            return [request.notice, text("Allow it on the phone only if both values match.",
                                         "휴대폰에 같은 값이 보일 때만 승인하세요.")]
                .filter { !$0.isEmpty }.joined(separator: " ")
        }
        if recovering && phase != .approval {
            if prompt == .unneeded, let outage = outage, outage < 20 {
                return text("This happens by itself. No action or password is needed.",
                            "자동으로 연결됩니다. 조작이나 암호는 필요 없습니다.")
            }
            // Later the reason helps more than the promise.
            if phase == .connecting { return phase.guidance("", prompt: prompt) }
            return detail.isEmpty ? text("If it takes long, check sharing and Wi-Fi on the phone.",
                                         "오래 걸리면 휴대폰의 공유와 Wi-Fi를 확인하세요.") : detail
        }
        guard connected else { return phase.guidance(detail, prompt: prompt) }
        // Retry keeps the administrator's approval while the tunnel is up. It
        // is mentioned only here for that reason.
        let free = text(" No password is needed.", " 암호는 묻지 않습니다.")
        switch issue {
        case .phoneSilent:
            return text("zRelay keeps trying. If it takes long, check the phone or retry.",
                        "계속 확인하고 있습니다. 길어지면 휴대폰을 확인하거나 다시 시도하세요.") + free
        case .noReport:
            return text("No status for a few seconds. zRelay checks this by itself.",
                        "몇 초째 연결 상태가 오지 않습니다. zRelay가 스스로 확인합니다.")
        case .internetDown:
            return text("Check mobile data on the phone, then retry.",
                        "휴대폰의 모바일 데이터를 확인한 뒤 다시 시도하세요.") + free
        case .signIn:
            return text("Check on the phone whether its network asks you to sign in.",
                        "휴대폰 네트워크에 로그인이 필요한지 확인하세요.")
        case .tailscaleDown:
            if network.tailscale == .needsLogin { return text("Sign in to Tailscale on this Mac.", "이 Mac에서 Tailscale에 로그인하세요.") }
            if network.tailscale == .stopped { return text("Turn on Tailscale on this Mac.", "이 Mac에서 Tailscale을 켜세요.") }
            return (network.internet == .online ? text("Internet works. ", "인터넷은 정상입니다. ") :
                    text("The phone is connected. ", "휴대폰은 연결됐습니다. ")) +
                text("Retry if Tailscale stays offline.", "계속 끊겨 있으면 다시 시도하세요.") + free
        case .deviceSilent:
            return text("Check that the other device is on, or retry.",
                        "상대 기기가 켜져 있는지 확인하거나 다시 시도하세요.") + free
        case .waiting:
            return text("Waiting for the current ping. You can retry.",
                        "응답을 기다리고 있습니다. 다시 시도해도 됩니다.") + free
        case .bypass:
            return text("Tailscale may not use the phone. Check for Ethernet or another connection.",
                        "Tailscale이 휴대폰을 거치지 않을 수 있습니다. 이더넷 같은 다른 연결을 확인하세요.")
        case .crowded:
            return text("Near the connection limit. Pause apps that use a lot of traffic.",
                        "연결 수가 한도에 가깝습니다. 통신량이 많은 앱을 잠시 멈추세요.")
        case .phoneSlow:
            return text("In zRelay on the phone, turn on “Keep the screen on, dimmed”, or move closer.",
                        "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜거나 더 가까이 두세요.")
        case .deviceSlow:
            if peer.relay != nil {
                return text("Tailscale uses a relay server, which adds delay. You can retry.",
                            "Tailscale이 중간 서버를 거쳐 느립니다. 다시 시도해도 됩니다.") + free
            }
            return text("The other device or its network is slow. You can retry.",
                        "상대 기기나 그쪽 네트워크가 느립니다. 다시 시도해도 됩니다.") + free
        case .partial:
            return text("Only one of Google and Cloudflare replied.", "Google과 Cloudflare 중 한 곳만 응답했습니다.")
        case .login: return text("Tailscale needs you to sign in.", "Tailscale 로그인이 필요합니다.")
        case nil:
            return text("All apps use the phone’s connection.", "모든 앱이 휴대폰 인터넷을 사용합니다.")
        }
    }

    private static func clock(_ seconds: TimeInterval?) -> String {
        guard let seconds = seconds else { return "" }
        let total = max(0, Int(seconds))
        return total >= 3600 ? String(format: "%d:%02d:%02d", total / 3600, total / 60 % 60, total % 60) :
            String(format: "%d:%02d", total / 60, total % 60)
    }

    var elapsed: String { phase == .tunnel || phase == .browser ? Self.clock(duration) : "" }
    var elapsedLabel: String { elapsed.isEmpty ? "" : text("Connected for ", "연결 시간 ") + elapsed }

    // What fills the space for the largest number.
    enum Hero: Equatable {
        case number(String, unit: String, caption: Phrase)
        case words(String, caption: Phrase)
        case approval(ApprovalRequest)
        case step(Int)
        case none
    }

    static let steps = [text("Find phone", "휴대폰 찾기"), text("Approve", "휴대폰 승인"),
                        text("Set up network", "네트워크 설정")]

    var hero: Hero {
        if let request = approval { return .approval(request) }
        if connected {
            switch reading {
            case .timeout: return .words(reading.number, caption: readingSource)
            case .missing: return .words(text("Measuring…", "측정 중…"), caption: readingSource)
            default: return .number(reading.number, unit: reading.unit, caption: readingSource)
            }
        }
        if recovering && phase != .approval {
            return .number(Self.clock(outage ?? 0), unit: "", caption: Phrase(text("Since the link was lost", "연결이 끊긴 뒤 지난 시간")))
        }
        switch phase {
        case .joining, .searching, .disconnected, .connecting: return .step(step)
        default: return .none
        }
    }

    // MARK: menu bar

    var bar: BarContent {
        let alert = "exclamationmark.triangle.fill"
        switch phase {
        case .idle, .stopping: return .quiet
        case .approval: return .mark("key.fill", nil)
        case .error, .fatal: return .mark(alert, nil)
        case .browser: return .mark(Self.internetSymbol, nil)
        case .tunnel: break
        default: return .mark(recovering || phase == .disconnected ? "arrow.triangle.2.circlepath" : "ellipsis", nil)
        }
        switch issue {
        case .phoneSilent: return .mark(alert, Self.phoneSymbol)
        case .noReport: return .mark("arrow.triangle.2.circlepath", nil)
        case .internetDown, .signIn: return .mark(alert, Self.internetSymbol)
        case .tailscaleDown, .deviceSilent: return .mark(alert, Self.tailscaleSymbol)
        default: return reading == .timeout ? .mark("xmark", nil) : .number(reading.number, reading.unit)
        }
    }

    var summary: String {
        (["zRelay", title, elapsedLabel] + (connected ? [] : [note]) + hops.map { $0.spoken })
            .filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

// MARK: - menu bar drawing

enum BarContent: Hashable {
    case quiet
    case number(String, String)
    case mark(String, String?)
}

// Drawing code has no actor. AppKit decides when and where an image draws.
func drawSymbol(_ name: String, center: NSPoint, point: CGFloat, weight: NSFont.Weight = .semibold, color: NSColor) {
    guard let symbol = NSImage(systemSymbolName: name, accessibilityDescription: nil)?
        .withSymbolConfiguration(.init(pointSize: point, weight: weight)),
        let context = NSGraphicsContext.current?.cgContext else { return }
    let size = symbol.size
    let frame = NSRect(x: center.x - size.width / 2, y: center.y - size.height / 2, width: size.width, height: size.height)
    context.beginTransparencyLayer(auxiliaryInfo: nil)
    symbol.draw(in: frame, from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: true, hints: nil)
    color.set()
    frame.insetBy(dx: -1, dy: -1).fill(using: .sourceIn)
    context.endTransparencyLayer()
}

// The item keeps one width while the app is connecting or connected, so a
// changing ping never moves the icons beside it.
@MainActor
enum BarArt {
    nonisolated static let height: CGFloat = 18
    nonisolated static let glyph = NSSize(width: 17, height: 18)
    private nonisolated static let gap: CGFloat = 4
    private nonisolated(unsafe) static let digits = NSFont.monospacedDigitSystemFont(ofSize: 12.5, weight: .medium)
    private nonisolated(unsafe) static let units = NSFont.systemFont(ofSize: 9.5, weight: .medium)
    private static var cache: [BarContent: NSImage] = [:]
    private static var small: [BarContent: NSImage] = [:]

    private nonisolated static func width(_ string: String, _ font: NSFont) -> CGFloat {
        ceil((string as NSString).size(withAttributes: [.font: font]).width)
    }

    static var slot: CGFloat { width("888", digits) + 2 + width("ms", units) }
    static var fullWidth: CGFloat { glyph.width + gap + slot }

    // The drawn part only, for places without neighbours to keep still.
    static func contentWidth(_ content: BarContent) -> CGFloat {
        switch content {
        case .quiet: return glyph.width
        case let .number(number, unit):
            return glyph.width + gap + max(width(number, digits), width("88", digits)) + (unit.isEmpty ? 0 : 2 + width("ms", units))
        case let .mark(_, place): return glyph.width + gap + (place == nil ? 14 : 30)
        }
    }

    // The same two-node path as the app icon.
    private nonisolated static func drawGlyph(alpha: CGFloat) {
        let ink = NSColor.black.withAlphaComponent(alpha)
        ink.set()
        let path = NSBezierPath()
        path.lineWidth = 1.8
        path.lineCapStyle = .round
        path.lineJoinStyle = .round
        let left: CGFloat = 3.4, right: CGFloat = 13.6, top: CGFloat = 13.6, bottom: CGFloat = 4.4
        path.move(to: NSPoint(x: left, y: top))
        path.line(to: NSPoint(x: right, y: top))
        path.line(to: NSPoint(x: left, y: bottom))
        path.line(to: NSPoint(x: right, y: bottom))
        for center in [NSPoint(x: left, y: top), NSPoint(x: right, y: bottom)] {
            path.appendOval(in: NSRect(x: center.x - 1.4, y: center.y - 1.4, width: 2.8, height: 2.8))
        }
        path.stroke()
    }

    static func image(_ content: BarContent, compact: Bool = false) -> NSImage {
        if let hit = compact ? small[content] : cache[content] { return hit }
        if cache.count + small.count > 200 { cache = [:]; small = [:] }
        let wide = !compact && content != .quiet
        let image = NSImage(size: NSSize(width: wide ? fullWidth : glyph.width, height: height), flipped: false) { _ in
            draw(content, wide: wide)
            return true
        }
        image.isTemplate = true
        if compact { small[content] = image } else { cache[content] = image }
        return image
    }

    private nonisolated static func draw(_ content: BarContent, wide: Bool) {
        guard let context = NSGraphicsContext.current?.cgContext else { return }
        context.beginTransparencyLayer(auxiliaryInfo: nil)
        defer { context.endTransparencyLayer() }
        drawGlyph(alpha: content == .quiet ? 0.45 : 1)
        let start = glyph.width + gap
        switch content {
        case .quiet: break
        case let .number(number, unit):
            guard wide else { break }
            let base = NSPoint(x: start, y: 4.6)
            (number as NSString).draw(at: NSPoint(x: base.x, y: base.y + digits.descender),
                                      withAttributes: [.font: digits, .foregroundColor: NSColor.black])
            (unit as NSString).draw(at: NSPoint(x: base.x + width(number, digits) + 2, y: base.y + units.descender),
                                    withAttributes: [.font: units, .foregroundColor: NSColor.black])
        case let .mark(symbol, place):
            guard wide else {
                // Cut a clear ring so that the badge stays readable on the glyph.
                let center = NSPoint(x: 12.6, y: 5)
                context.setBlendMode(.clear)
                context.fillEllipse(in: CGRect(x: center.x - 5.6, y: center.y - 5.6, width: 11.2, height: 11.2))
                context.setBlendMode(.normal)
                drawSymbol(symbol, center: center, point: 7.5, weight: .bold, color: .black)
                break
            }
            drawSymbol(symbol, center: NSPoint(x: start + 7, y: 9), point: 11.5, color: .black)
            if let place = place { drawSymbol(place, center: NSPoint(x: start + 23, y: 9), point: 10.5, color: .black) }
        }
    }
}

// MARK: - panel views

// Each column is one attempt, newest on the right. A timeout is an open
// column with a cross and an unknown attempt is a dot, so neither can pass
// for a fast reply.
@MainActor
final class ReplyStrip: NSView {
    private let labeled: Bool
    private let clock = DateFormatter()
    private(set) var samples: [PeerSample] = []
    override var isFlipped: Bool { true }

    init(frame: NSRect, labeled: Bool) {
        self.labeled = labeled
        super.init(frame: frame)
        clock.dateFormat = "mm:ss"
        setAccessibilityElement(true)
        setAccessibilityRole(.image)
        setAccessibilityLabel(text("Recent replies, oldest first", "최근 응답, 오래된 순서"))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ values: [PeerSample]) {
        samples = Array(values.suffix(10))
        setAccessibilityValue(samples.map { sample in
            let result: String
            switch sample.result {
            case let .reply(ms, _): result = Reading.reply(ms).label
            case .loss: result = Reading.timeout.label
            case .unknown: result = text("no result", "결과 없음")
            }
            return clock.string(from: sample.at) + " " + result
        }.joined(separator: ", "))
        needsDisplay = true
    }

    override func draw(_ rect: NSRect) {
        let slot = bounds.width / 10
        let bar = min(labeled ? 20 : 7, slot - 3)
        let top: CGFloat = labeled ? 14 : 1, base = bounds.height - (labeled ? 17 : 1)
        let peak = CGFloat(max(40, samples.reduce(0) { high, sample in
            if case let .reply(ms, _) = sample.result { return max(high, ms) }
            return high
        }))
        NSColor.labelColor.withAlphaComponent(0.15).setFill()
        NSRect(x: 0, y: base, width: bounds.width, height: 1).fill()
        let first = 10 - samples.count
        for (index, sample) in samples.enumerated() {
            let center = slot * (CGFloat(first + index) + 0.5)
            let latest = index == samples.count - 1
            switch sample.result {
            case let .reply(ms, _):
                let height = max(2, (base - top) * CGFloat(ms) / peak)
                (ms >= 1000 ? NSColor.systemRed : ms >= 200 ? .systemOrange :
                    .labelColor.withAlphaComponent(latest ? 0.75 : 0.35)).setFill()
                NSBezierPath(roundedRect: NSRect(x: center - bar / 2, y: base - height, width: bar, height: height),
                             xRadius: min(2, height / 2), yRadius: min(2, height / 2)).fill()
            case .loss:
                let frame = NSRect(x: center - bar / 2 + 0.5, y: top + 0.5, width: bar - 1, height: base - top - 0.5)
                let outline = NSBezierPath(roundedRect: frame, xRadius: 2, yRadius: 2)
                NSColor.systemRed.withAlphaComponent(0.15).setFill()
                outline.fill()
                if labeled {
                    outline.setLineDash([2, 2], count: 2, phase: 0)
                    NSColor.systemRed.setStroke()
                    outline.stroke()
                }
                drawSymbol("xmark", center: NSPoint(x: center, y: frame.midY), point: labeled ? 9 : 7, weight: .bold, color: .systemRed)
            case .unknown:
                NSColor.secondaryLabelColor.setFill()
                NSBezierPath(ovalIn: NSRect(x: center - 1.5, y: base - 6, width: 3, height: 3)).fill()
            }
            guard labeled else { continue }
            func write(_ string: String, _ size: CGFloat, _ weight: NSFont.Weight, _ color: NSColor, top: (CGFloat) -> CGFloat) {
                let style: [NSAttributedString.Key: Any] = [.font: NSFont.monospacedDigitSystemFont(ofSize: size, weight: weight),
                                                            .foregroundColor: color]
                let area = (string as NSString).size(withAttributes: style)
                (string as NSString).draw(at: NSPoint(x: center - area.width / 2, y: top(area.height)), withAttributes: style)
            }
            write(clock.string(from: sample.at), 9, .regular, .secondaryLabelColor) { _ in base + 4 }
            if case let .reply(ms, _) = sample.result {
                let height = max(2, (base - top) * CGFloat(ms) / peak)
                write(ms >= 1000 ? String(format: "%.1fs", Double(ms) / 1000) : String(ms), 10, latest ? .semibold : .regular,
                      latest ? .labelColor : .secondaryLabelColor) { base - height - $0 - 1 }
            }
        }
    }
}

// Draws the way out as one line: this Mac, then each hop. The part leading
// into a hop shows whether traffic gets there.
@MainActor
private final class PathCanvas: NSView {
    struct Stop {
        let symbol: String
        let state: HopState
        let linked: Bool
        let cut: Bool
    }

    var stops: [Stop] = []
    var origin = NSPoint.zero
    var firstStop: CGFloat = 0
    var pitch: CGFloat = 42
    var node: CGFloat = 24
    var markX: CGFloat = 0
    var markOffset: CGFloat = 0
    override var isFlipped: Bool { true }

    override func draw(_ rect: NSRect) {
        NSColor.separatorColor.setFill()
        NSRect(x: origin.x - node / 2, y: 0, width: bounds.width - 2 * (origin.x - node / 2), height: 1).fill()
        guard !stops.isEmpty else { return }
        var previous = origin.y + 4
        for (index, stop) in stops.enumerated() {
            let center = NSPoint(x: origin.x, y: firstStop + CGFloat(index) * pitch)
            segment(stop, from: previous + 3, to: center.y - node / 2 - 3)
            let circle = NSRect(x: center.x - node / 2, y: center.y - node / 2, width: node, height: node)
            let idle = stop.state == .unknown
            (idle ? NSColor.labelColor.withAlphaComponent(0.1) : stop.state.color).setFill()
            NSBezierPath(ovalIn: circle).fill()
            drawSymbol(stop.symbol, center: center, point: node * 0.5, color: idle ? .secondaryLabelColor : .white)
            drawSymbol(stop.state.mark, center: NSPoint(x: markX, y: center.y + markOffset), point: 8, weight: .bold,
                       color: stop.state.color)
            previous = center.y + node / 2
        }
        NSColor.secondaryLabelColor.setFill()
        NSBezierPath(ovalIn: NSRect(x: origin.x - 4, y: origin.y - 4, width: 8, height: 8)).fill()
    }

    private func segment(_ stop: Stop, from top: CGFloat, to bottom: CGFloat) {
        guard bottom > top else { return }
        let line = NSBezierPath()
        line.lineCapStyle = .round
        line.lineWidth = 3
        let x = origin.x
        if stop.state == .broken || stop.cut {
            drawSymbol("xmark", center: NSPoint(x: x, y: (top + bottom) / 2), point: 9, weight: .heavy, color: .systemRed)
            return
        }
        line.move(to: NSPoint(x: x, y: top + 1))
        line.line(to: NSPoint(x: x, y: bottom - 1))
        if stop.linked, stop.state == .good || stop.state == .attention {
            stop.state.color.setStroke()
        } else {
            line.setLineDash([0.1, 5], count: 2, phase: 0)
            (stop.state == .waiting && stop.linked ? stop.state.color : NSColor.labelColor.withAlphaComponent(0.25)).setStroke()
        }
        line.stroke()
    }
}

@MainActor
private final class BadgeView: NSView {
    var state = HopState.unknown { didSet { if state != oldValue { needsDisplay = true } } }

    override func draw(_ rect: NSRect) {
        let names: [HopState: String] = [.good: "checkmark.circle.fill", .attention: "exclamationmark.circle.fill",
                                         .broken: "xmark.circle.fill", .waiting: "ellipsis.circle.fill", .unknown: "minus.circle.fill"]
        drawSymbol(names[state]!, center: NSPoint(x: bounds.midX, y: bounds.midY), point: bounds.height * 0.72, color: state.color)
    }
}

// The way to a first connection: find the phone, approve, set up the network.
@MainActor
private final class StepView: NSView {
    var step = 0 {
        didSet {
            setAccessibilityLabel(text("Step \(step + 1) of \(StatusReadout.steps.count): ", "\(StatusReadout.steps.count)단계 중 \(step + 1)단계: ") +
                                  StatusReadout.steps[step])
            needsDisplay = true
        }
    }
    private let point: CGFloat
    override var isFlipped: Bool { true }

    init(frame: NSRect, point: CGFloat) {
        self.point = point
        super.init(frame: frame)
        setAccessibilityElement(true)
        setAccessibilityRole(.staticText)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func draw(_ rect: NSRect) {
        let slot = bounds.width / CGFloat(StatusReadout.steps.count), size = point * 1.8, middle = size / 2 + 1
        for (index, name) in StatusReadout.steps.enumerated() {
            let center = slot * (CGFloat(index) + 0.5)
            if index > 0 {
                (index <= step ? NSColor.systemGreen : .labelColor.withAlphaComponent(0.15)).setFill()
                NSRect(x: center - slot + size / 2 + 5, y: middle - 1, width: slot - size - 10, height: 2).fill()
            }
            (index < step ? NSColor.systemGreen : index == step ? .systemBlue : .labelColor.withAlphaComponent(0.1)).setFill()
            NSBezierPath(ovalIn: NSRect(x: center - size / 2, y: middle - size / 2, width: size, height: size)).fill()
            if index < step {
                drawSymbol("checkmark", center: NSPoint(x: center, y: middle), point: point * 0.8, weight: .bold, color: .white)
            } else {
                write(String(index + 1), NSPoint(x: center, y: middle - point * 0.62), .semibold, index == step ? .white : .secondaryLabelColor)
            }
            write(name, NSPoint(x: center, y: size + 6), index == step ? .semibold : .regular, index == step ? .labelColor : .secondaryLabelColor)
        }
    }

    private func write(_ string: String, _ top: NSPoint, _ weight: NSFont.Weight, _ color: NSColor) {
        let style: [NSAttributedString.Key: Any] = [.font: NSFont.systemFont(ofSize: point, weight: weight), .foregroundColor: color]
        let size = (string as NSString).size(withAttributes: style)
        (string as NSString).draw(at: NSPoint(x: top.x - size.width / 2, y: top.y), withAttributes: style)
    }
}

// A titled group of label and value rows, as in System Settings.
@MainActor
private final class FactGroup: NSView {
    static let rowHeight: CGFloat = 25
    private let values: [NSTextField]
    override var isFlipped: Bool { true }

    init(width: CGFloat, title: String, rows: [String]) {
        values = rows.map { _ in NSTextField(labelWithString: "") }
        super.init(frame: NSRect(x: 0, y: 0, width: width, height: 20 + CGFloat(rows.count) * Self.rowHeight))
        let heading = NSTextField(labelWithString: title)
        heading.font = .systemFont(ofSize: 12, weight: .semibold)
        heading.textColor = .secondaryLabelColor
        heading.frame = NSRect(x: 0, y: 0, width: width, height: 17)
        addSubview(heading)
        for (index, name) in rows.enumerated() {
            let y = 20 + CGFloat(index) * Self.rowHeight + 4
            let label = NSTextField(labelWithString: name)
            label.font = .systemFont(ofSize: 12)
            let room = ceil(label.cell!.cellSize.width)
            label.frame = NSRect(x: 10, y: y, width: room, height: 17)
            let value = values[index]
            value.font = .monospacedDigitSystemFont(ofSize: 12, weight: .regular)
            value.textColor = .secondaryLabelColor
            value.alignment = .right
            value.lineBreakMode = .byTruncatingTail
            value.isSelectable = true
            value.setAccessibilityLabel(name)
            value.frame = NSRect(x: room + 16, y: y, width: width - room - 26, height: 17)
            addSubview(label)
            addSubview(value)
        }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ strings: [String]) {
        for (field, string) in zip(values, strings) where field.stringValue != string { field.stringValue = string }
    }

    override func draw(_ rect: NSRect) {
        let box = NSRect(x: 0.5, y: 20.5, width: bounds.width - 1, height: bounds.height - 21)
        let shape = NSBezierPath(roundedRect: box, xRadius: 8, yRadius: 8)
        NSColor.labelColor.withAlphaComponent(0.035).setFill()
        shape.fill()
        NSColor.separatorColor.setStroke()
        shape.stroke()
        NSColor.separatorColor.setFill()
        for index in 1..<max(1, values.count) {
            NSRect(x: 12, y: 20 + CGFloat(index) * Self.rowHeight, width: bounds.width - 24, height: 1).fill()
        }
    }
}

@MainActor
final class ActionButton: NSButton {
    var onPress: (() -> Void)?

    convenience init(_ title: String, _ onPress: (() -> Void)? = nil) {
        self.init(title: title, target: nil, action: nil)
        self.onPress = onPress
        target = self
        action = #selector(press)
        bezelStyle = .rounded
    }

    @objc private func press() { onPress?() }
}

// Text that is cut off or shortened by AppKit anywhere below a view. AppKit
// offers an expansion frame exactly when it had to shorten a label.
@MainActor
func clippedText(in root: NSView) -> [String] {
    guard !root.isHidden else { return [] }
    var found: [String] = []
    if let button = root as? NSButton, button.intrinsicContentSize.width > button.frame.width {
        found.append(button.title)
    } else if let field = root as? NSTextField, !field.stringValue.isEmpty, let cell = field.cell {
        if field.lineBreakMode == .byWordWrapping {
            let room = NSRect(x: 0, y: 0, width: field.frame.width, height: 10_000)
            if cell.cellSize(forBounds: room).height > field.frame.height + 1 { found.append(field.stringValue) }
        } else if cell.cellSize.width > field.frame.width || !cell.expansionFrame(withFrame: field.bounds, in: field).isEmpty {
            found.append(field.stringValue)
        }
    }
    return found + root.subviews.flatMap { clippedText(in: $0) }
}

@MainActor
private final class FlippedView: NSView {
    override var isFlipped: Bool { true }
}

// The compact form sits at the top of the menu. The detailed form is a window
// with the same summary first and technical rows below it.
@MainActor
final class NetworkPanel {
    let view: NSView
    var onCheck: (() -> Void)?
    var onPrimary: (() -> Void)?
    var onRefresh: (() -> Void)?
    var onDisconnect: (() -> Void)?
    var onMenu: ((NSView) -> Void)?
    private let detail: Bool
    private let page = FlippedView()
    private let canvas = PathCanvas()
    private let badge = BadgeView()
    private let steps: StepView
    private let title = NSTextField(labelWithString: "")
    private let clock = NSTextField(labelWithString: "")
    private let note = NSTextField(wrappingLabelWithString: "")
    private let number = NSTextField(labelWithString: "")
    private let source = NSTextField(labelWithString: "")
    private let strip: ReplyStrip
    private let stripTitle = NSTextField(labelWithString: text("Recent replies", "최근 응답"))
    private let codeTitle = NSTextField(labelWithString: text("Mac code", "Mac 기기 코드"))
    private let code = NSTextField(labelWithString: "")
    private let addressTitle = NSTextField(labelWithString: text("Mac IP", "Mac IP"))
    private let address = NSTextField(labelWithString: "")
    private let rates = NSTextField(labelWithString: "")
    private var rows: [(name: NSTextField, word: NSTextField, value: NSTextField, age: NSTextField)] = []
    private let check = ActionButton(text("Check", "확인"))
    private var groups: [FactGroup] = []
    private let primary = ActionButton("")
    private let refresh = ActionButton(text("Refresh", "새로 고침"))
    private let disconnect = ActionButton(text("Disconnect", "연결 해제"))
    private let more = ActionButton(text("Menu", "메뉴"))
    private let noteTop: CGFloat
    private let noteShort: CGFloat
    private var facts: CGFloat = 0
    private let footer = NSTextField(wrappingLabelWithString: text(
        "Old results are removed instead of shown. – means there is no recent result.",
        "오래된 결과는 표시하지 않습니다. –는 최근 결과가 없다는 뜻입니다."))
    private static let barHeight: CGFloat = 52
    private let summaryHeight: CGFloat
    private let heroTop: CGFloat
    private let numberSize: CGFloat
    // The open menu cannot give back height, so it only grows until it closes.
    var menuOpen = false

    init(detail: Bool = false) {
        self.detail = detail
        let width: CGFloat = detail ? 500 : 320
        let inset: CGFloat = detail ? 24 : 16
        let full = width - inset * 2
        let right = width - inset
        heroTop = detail ? 86 : 67
        let heroHeight: CGFloat = detail ? 62 : 40
        let captionTop = heroTop + heroHeight
        let pathTop: CGFloat = 14
        summaryHeight = captionTop + (detail ? 26 : 22)
        numberSize = detail ? 52 : 34
        noteTop = detail ? 51 : 34
        noteShort = detail ? 34 : 32
        let stripWidth: CGFloat = detail ? 290 : 104
        strip = ReplyStrip(frame: NSRect(x: right - stripWidth, y: heroTop + (detail ? -2 : 6), width: stripWidth,
                                         height: heroHeight + (detail ? 18 : -8)), labeled: detail)
        steps = StepView(frame: NSRect(x: inset, y: heroTop + 8, width: full, height: heroHeight + 6), point: detail ? 13 : 11)

        var surface: NSView = page
        func place(_ field: NSTextField, _ frame: NSRect, _ font: NSFont, _ color: NSColor = .labelColor, right: Bool = false) {
            field.frame = frame
            field.font = font
            field.textColor = color
            field.alignment = right ? .right : .left
            field.lineBreakMode = .byTruncatingTail
            surface.addSubview(field)
        }

        let titleSize: CGFloat = detail ? 19 : 14, noteSize: CGFloat = detail ? 13 : 12, small: CGFloat = detail ? 12 : 11
        let titleTop: CGFloat = detail ? 20 : 11
        let titleHeight = ceil(titleSize * 1.4)
        let badgeSize: CGFloat = detail ? 26 : 20
        badge.frame = NSRect(x: inset + (detail ? 11 : 8) - badgeSize / 2, y: titleTop + (titleHeight - badgeSize) / 2 - (detail ? 2 : 1),
                             width: badgeSize, height: badgeSize)
        page.addSubview(badge)
        page.addSubview(steps)
        let titleX = inset + (detail ? 28 : 21)
        place(title, NSRect(x: titleX, y: titleTop, width: right - titleX - 70, height: titleHeight),
              .systemFont(ofSize: titleSize, weight: .semibold))
        place(clock, NSRect(x: right - 70, y: titleTop + (titleHeight - 16) / 2, width: 70, height: 16),
              .monospacedDigitSystemFont(ofSize: small, weight: .regular), .secondaryLabelColor, right: true)
        place(note, NSRect(x: inset - 2, y: noteTop, width: full + 4, height: noteShort),
              .systemFont(ofSize: noteSize), .secondaryLabelColor)
        note.lineBreakMode = .byWordWrapping
        note.maximumNumberOfLines = 0
        note.cell?.truncatesLastVisibleLine = true

        place(number, NSRect(x: inset - 3, y: heroTop, width: full - stripWidth, height: heroHeight), .systemFont(ofSize: numberSize))
        place(source, NSRect(x: inset - 2, y: captionTop, width: full - (detail ? stripWidth : 78), height: 16),
              .systemFont(ofSize: small), .secondaryLabelColor)
        page.addSubview(strip)
        place(stripTitle, NSRect(x: right - stripWidth, y: captionTop, width: stripWidth + 2, height: 16),
              .systemFont(ofSize: small), .secondaryLabelColor, right: true)

        let mono = NSFont.monospacedSystemFont(ofSize: detail ? 19 : 14, weight: .semibold)
        let split = inset + full * 0.53
        place(codeTitle, NSRect(x: inset - 2, y: heroTop + 8, width: split - inset, height: 16), .systemFont(ofSize: small), .secondaryLabelColor)
        place(code, NSRect(x: inset - 2, y: heroTop + 24, width: split - inset, height: 26), mono)
        place(addressTitle, NSRect(x: split - 2, y: heroTop + 8, width: right - split + 4, height: 16), .systemFont(ofSize: small), .secondaryLabelColor)
        place(address, NSRect(x: split - 2, y: heroTop + 24, width: right - split + 4, height: 26), mono)

        surface = canvas
        canvas.node = detail ? 30 : 24
        canvas.pitch = detail ? 50 : 42
        canvas.origin = NSPoint(x: inset + canvas.node / 2, y: pathTop + 8)
        canvas.firstStop = canvas.origin.y + (detail ? 40 : 34)
        let textX = inset + canvas.node + 10
        canvas.markX = textX + 6
        canvas.markOffset = detail ? 10 : 9
        let nameSize: CGFloat = detail ? 14 : 13
        let mac = NSTextField(labelWithString: text("This Mac", "이 Mac"))
        place(mac, NSRect(x: textX - 2, y: pathTop, width: 80, height: 16), .systemFont(ofSize: small), .secondaryLabelColor)
        place(rates, NSRect(x: textX + 70, y: pathTop - 1, width: right - textX - 68, height: 17),
              .monospacedDigitSystemFont(ofSize: small + 1, weight: .medium), right: true)
        for index in 0..<3 {
            let middle = canvas.firstStop + CGFloat(index) * canvas.pitch
            let row = (name: NSTextField(labelWithString: ""), word: NSTextField(labelWithString: ""),
                       value: NSTextField(labelWithString: ""), age: NSTextField(labelWithString: ""))
            let top = middle - (detail ? 19 : 17), below = middle + (detail ? 2 : 1)
            place(row.name, NSRect(x: textX - 2, y: top, width: right - textX - 70, height: 19), .systemFont(ofSize: nameSize, weight: .medium))
            place(row.value, NSRect(x: right - 74, y: top, width: 76, height: 19),
                  .monospacedDigitSystemFont(ofSize: nameSize, weight: .medium), right: true)
            place(row.word, NSRect(x: textX + 13, y: below, width: right - textX - 77, height: 16), .systemFont(ofSize: small))
            place(row.age, NSRect(x: right - 66, y: below, width: 68, height: 16),
                  .monospacedDigitSystemFont(ofSize: small, weight: .regular), .secondaryLabelColor, right: true)
            rows.append(row)
        }
        check.controlSize = .small
        check.font = .systemFont(ofSize: NSFont.systemFontSize(for: .small))
        check.sizeToFit()
        let checkWidth = max(58, check.frame.width)
        check.frame = check.frame(forAlignmentRect: NSRect(x: right - checkWidth, y: canvas.firstStop + canvas.pitch - 10,
                                                           width: checkWidth, height: 20))
        check.setAccessibilityLabel(text("Check Internet access", "인터넷 연결 확인"))
        canvas.addSubview(check)
        var bottom = canvas.firstStop + canvas.pitch * 2 + canvas.node / 2 + (detail ? 22 : 10)

        guard detail else {
            canvas.frame = NSRect(x: 0, y: summaryHeight, width: width, height: bottom)
            page.addSubview(canvas)
            page.frame = NSRect(x: 0, y: 0, width: width, height: canvas.frame.maxY)
            view = page
            describe()
            return
        }
        for (heading, names) in [
            (text("Replies", "응답 기록"), [text("Average / min / max", "평균 / 최소 / 최대"), text("Timed out", "시간 초과"),
                                        text("Method", "측정 방법")]),
            (text("Connection", "연결"), [text("Phone address", "휴대폰 주소"), text("Interfaces", "인터페이스"),
                                       text("IPv4 default route", "IPv4 기본 경로"), text("Transport", "전송 방식"),
                                       text("Open connections", "연결 수"), text("In progress", "처리 중")]),
            (text("Traffic", "통신량"), [text("Through zRelay, total", "zRelay 누적"), text("Whole Mac, now", "Mac 전체 속도")]),
            (text("Internet check", "인터넷 확인"), ["Google", "Cloudflare", text("Repeat", "반복")])
        ] {
            let group = FactGroup(width: full, title: heading, rows: names)
            group.setFrameOrigin(NSPoint(x: inset, y: 0))
            canvas.addSubview(group)
            groups.append(group)
        }
        facts = bottom
        place(footer, NSRect(x: inset - 2, y: 0, width: full + 4, height: 16), .systemFont(ofSize: 11), .secondaryLabelColor)
        canvas.frame = NSRect(x: 0, y: summaryHeight, width: width, height: 0)
        page.addSubview(canvas)
        page.frame.size.width = width
        let container = FlippedView()
        view = container
        stackFacts(connected: true)
        bottom = page.frame.height
        container.frame = NSRect(origin: .zero, size: fittingSize)
        let scroll = NSScrollView(frame: page.frame)
        scroll.documentView = page
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = true
        scroll.scrollerStyle = .overlay
        scroll.autohidesScrollers = true
        scroll.autoresizingMask = [.width, .height]
        container.addSubview(scroll)
        let line = NSBox(frame: NSRect(x: 0, y: bottom, width: width, height: 1))
        line.boxType = .separator
        line.autoresizingMask = [.width, .minYMargin]
        container.addSubview(line)
        primary.frame = primary.frame(forAlignmentRect: NSRect(x: right - 126, y: bottom + 14, width: 126, height: 24))
        refresh.frame = refresh.frame(forAlignmentRect: NSRect(x: right - 226, y: bottom + 14, width: 92, height: 24))
        more.frame = more.frame(forAlignmentRect: NSRect(x: inset, y: bottom + 14, width: 80, height: 24))
        disconnect.isHidden = true
        disconnect.frame = refresh.frame
        for button in [primary, disconnect, refresh, more] {
            button.autoresizingMask = [.minYMargin]
            container.addSubview(button)
        }
        describe()
        primary.onPress = { [weak self] in self?.onPrimary?() }
        refresh.onPress = { [weak self] in self?.onRefresh?() }
        disconnect.onPress = { [weak self] in self?.onDisconnect?() }
        more.onPress = { [weak self] in
            guard let self = self else { return }
            self.onMenu?(self.more)
        }
    }

    // Counters of a tunnel that is not there would only be a list of dashes.
    private func stackFacts(connected: Bool) {
        var bottom = facts
        for (index, group) in groups.enumerated() {
            group.isHidden = index < 2 && !connected
            guard !group.isHidden else { continue }
            group.setFrameOrigin(NSPoint(x: group.frame.minX, y: bottom))
            bottom = group.frame.maxY + 14
        }
        footer.setFrameOrigin(NSPoint(x: footer.frame.minX, y: bottom - 2))
        canvas.setFrameSize(NSSize(width: canvas.frame.width, height: bottom + 24))
        page.setFrameSize(NSSize(width: page.frame.width, height: canvas.frame.maxY))
    }

    // The size that shows everything without scrolling.
    var fittingSize: NSSize {
        NSSize(width: page.frame.width, height: page.frame.height + (detail ? Self.barHeight : 0))
    }

    private func describe() {
        check.onPress = { [weak self] in self?.onCheck?() }
        view.setAccessibilityRole(.group)
        view.setAccessibilityLabel(text("zRelay network status", "zRelay 네트워크 상태"))
    }

    // The window can be the only way in, so it carries the main action.
    // Disconnect stays beside it at its own place, so that a changing state
    // never puts Disconnect under a click that was meant for Retry.
    func setPrimary(_ title: String?, enabled: Bool, isDefault: Bool, disconnects: Bool) {
        disconnect.isHidden = !disconnects
        primary.isHidden = title == nil
        primary.keyEquivalent = isDefault ? "\r" : ""
        primary.isEnabled = enabled
        if let title = title, primary.title != title { primary.title = title }
        // Each button is as wide as its title needs, starting from the right.
        var edge = page.frame.width - more.alignmentRect(forFrame: more.frame).minX
        for button in [primary, disconnect, refresh] where !button.isHidden {
            let width = max(92, button.intrinsicContentSize.width), old = button.alignmentRect(forFrame: button.frame)
            button.frame = button.frame(forAlignmentRect: NSRect(x: edge - width, y: old.minY, width: width, height: old.height))
            edge -= width + 8
        }
    }

    static func bytes(_ count: Double) -> String {
        guard count.isFinite, count >= 0 else { return "–" }
        var value = count
        let units = ["B", "KB", "MB", "GB", "TB"]
        var i = 0
        while value >= 999.5 && i + 1 < units.count { value /= 1000; i += 1 }
        return String(format: i > 0 && value < 99.95 ? "%.1f" : "%.0f", value) + " " + units[i]
    }

    static func rate(_ perSecond: Double?) -> String {
        guard let value = perSecond, value.isFinite, value >= 0 else { return "–" }
        return bytes(value) + "/s"
    }

    private static func pair(_ down: String, _ up: String) -> String { "↓ " + down + "   ↑ " + up }

    private func set(_ field: NSTextField, _ string: String) {
        guard field.stringValue != string else { return }
        field.stringValue = string
        field.toolTip = string.isEmpty ? nil : string
    }

    private func set(_ field: NSTextField, _ phrase: Phrase) {
        guard field.toolTip != phrase.full else { return }
        // A label keeps two points on each side of its text.
        set(field, phrase.fitting(field.frame.width - 5, field.font!))
        field.toolTip = phrase.full
        field.setAccessibilityLabel(phrase.full)
    }

    func update(_ value: StatusReadout) {
        badge.state = value.state
        set(title, value.title)
        set(clock, value.elapsed)
        clock.setAccessibilityLabel(value.elapsedLabel)
        set(note, value.note)
        note.textColor = value.state == .good || value.state == .unknown ? .secondaryLabelColor : .labelColor
        let connected = value.connected
        show(value.hero)
        strip.isHidden = !connected
        stripTitle.isHidden = !connected || detail
        strip.update(value.samples)

        let hops = value.hops
        for (row, hop) in zip(rows, hops) {
            set(row.name, hop.title)
            set(row.word, hop.word)
            set(row.value, hop.value)
            set(row.age, hop.age)
            row.word.textColor = hop.state == .good || hop.state == .unknown ? .secondaryLabelColor : .labelColor
            row.value.textColor = hop.value == "–" ? .tertiaryLabelColor : .labelColor
        }
        let unchecked = value.network.internet == .unknown && !value.network.checkingInternet
        check.isHidden = !unchecked
        rows[1].value.isHidden = unchecked
        let (down, up) = (Self.rate(value.history.download), Self.rate(value.history.upload))
        rates.isHidden = !connected
        set(rates, Self.pair(down, up))
        rates.setAccessibilityLabel(text("zRelay download \(down), upload \(up)", "zRelay 다운로드 \(down), 업로드 \(up)"))
        canvas.stops = hops.enumerated().map { index, hop in
            PathCanvas.Stop(symbol: hop.symbol, state: hop.state, linked: index == 0 || value.reachesPhone, cut: hop.cut)
        }
        canvas.needsDisplay = true
        if detail { updateFacts(value) }
    }

    private func show(_ hero: StatusReadout.Hero) {
        for view in [codeTitle, code, addressTitle, address, number, source, steps] { view.isHidden = true }
        var height = summaryHeight
        note.frame.size.height = noteShort
        let room = NSRect(x: 0, y: 0, width: note.frame.width, height: 10_000)
        let needed = ceil(note.cell?.cellSize(forBounds: room).height ?? 0)
        switch hero {
        case let .number(string, unit, caption):
            let label = NSMutableAttributedString(string: string, attributes: [
                .font: NSFont.monospacedDigitSystemFont(ofSize: numberSize, weight: .semibold), .kern: -0.5,
                .foregroundColor: NSColor.labelColor])
            if !unit.isEmpty {
                label.append(NSAttributedString(string: " " + unit, attributes: [
                    .font: NSFont.systemFont(ofSize: numberSize * 0.45, weight: .medium), .foregroundColor: NSColor.secondaryLabelColor]))
            }
            write(label, drop: 0, caption)
        case let .words(string, caption):
            // Rest on the same baseline as the number.
            let size = numberSize * (detail ? 0.5 : 0.6)
            write(NSAttributedString(string: string, attributes: [
                .font: NSFont.systemFont(ofSize: size, weight: .semibold), .foregroundColor: NSColor.labelColor]),
                  drop: (numberSize - size) * 0.967, caption)
        case let .approval(request):
            for view in [codeTitle, code, addressTitle, address] { view.isHidden = false }
            set(code, request.code)
            set(address, request.address)
        case .step where needed > noteShort + 1, .number where needed > noteShort + 1:
            // A long message matters more than the steps or a clock.
            note.frame.size.height = min(needed, summaryHeight - noteTop - 12)
        case let .step(step):
            steps.isHidden = false
            if steps.step != step || steps.accessibilityLabel() == nil { steps.step = step }
        case .none:
            // Nothing to measure. Give the message the room it needs and no more.
            note.frame.size.height = min(needed, summaryHeight - noteTop - 12)
            height = min(summaryHeight, note.frame.maxY + 13)
        }
        if menuOpen { height = max(height, canvas.frame.minY) }
        guard canvas.frame.minY != height else { return }
        canvas.setFrameOrigin(NSPoint(x: 0, y: height))
        page.setFrameSize(NSSize(width: page.frame.width, height: canvas.frame.maxY))
    }

    private func write(_ label: NSAttributedString, drop: CGFloat, _ caption: Phrase) {
        number.isHidden = false
        source.isHidden = false
        number.frame.origin.y = heroTop + drop
        if number.attributedStringValue != label { number.attributedStringValue = label }
        number.setAccessibilityLabel(caption.full + " " + label.string)
        set(source, caption)
    }

    private func updateFacts(_ value: StatusReadout) {
        let net = value.network, row = value.connected ? value.history.latest : nil
        let stats = ReplyStats(value.samples)
        stackFacts(connected: value.connected)
        groups[0].update([stats.timing, stats.loss, value.peer.selected ? text("ICMP ping every 5 s", "5초마다 ICMP ping") :
            text("Signed reply every 3 s", "3초마다 서명된 응답")])
        var connection = [value.connected && !value.detail.isEmpty ? value.detail : "–"]
        if let row = row {
            let mux = row.via == "mux" ? text("Multiplexed · \(row.lanes) Wi-Fi links", "다중화 · Wi-Fi 연결 \(row.lanes)개") :
                text("Separate streams", "개별 연결")
            var flows = "\(row.active) / \(row.limit)"
            if let tcp = row.tcp, let udp = row.udp { flows += " · TCP \(tcp) · UDP \(udp)" }
            connection += [(row.iface.isEmpty ? "–" : row.iface) + " → " + (row.link.isEmpty ? "–" : row.link),
                           row.primary ? text("Through the phone", "휴대폰 경유") : text("Another connection", "다른 연결 사용"),
                           mux, value.crowded ? text("Near limit · ", "한도 임박 · ") + flows : flows,
                           text("Opening \(row.pending) · DNS \(row.dns) · Delayed \(row.busy)",
                                "대기 \(row.pending) · DNS \(row.dns) · 지연 누적 \(row.busy)회")]
        } else {
            connection += [String](repeating: "–", count: 5)
        }
        groups[1].update(connection)
        groups[2].update([row.map { Self.pair(Self.bytes(Double($0.down)), Self.bytes(Double($0.up))) } ?? "–",
                          Self.pair(Self.rate(net.downloadBps), Self.rate(net.uploadBps)) + (net.interface.map { "   " + $0 } ?? "")])
        func site(_ index: Int) -> String {
            guard net.internetChecks.indices.contains(index) else { return text("Not checked", "확인 전") }
            let result = net.internetChecks[index]
            return (result.code == 0 ? text("No reply", "응답 없음") : "HTTP \(result.code)") + " · \(result.elapsedMs) ms"
        }
        groups[3].update([site(0), site(1), value.automatic ? text("Every 30 seconds", "30초마다") : text("Off", "꺼짐")])
    }

    // Visible text in reading order, for checks that must not depend on layout.
    var labels: [NSTextField] {
        func collect(_ root: NSView) -> [NSTextField] {
            root.isHidden ? [] : root.subviews.flatMap { child -> [NSTextField] in
                guard let field = child as? NSTextField else { return collect(child) }
                return field.isHidden || field.stringValue.isEmpty ? [] : [field]
            }
        }
        return collect(view)
    }

    var hasHistory: Bool { !strip.samples.isEmpty }
    var buttons: [String] { [primary, disconnect].filter { !$0.isHidden }.map { $0.title } }

    var clipped: [String] { clippedText(in: view) }

    static func selfTest() {
        precondition(rate(nil) == "–" && rate(.infinity) == "–" && rate(-1) == "–")
        precondition(rate(0) == "0 B/s" && rate(999) == "999 B/s")
        precondition(rate(1000) == "1.0 KB/s" && rate(1_000_000) == "1.0 MB/s")
        precondition(Reading.reply(18).label == "18 ms" && Reading.reply(3021).label == "3.0 s" &&
                     Reading.waiting.label == ">3 s" && Reading.reply(12_000).label == "12 s")

        // Every hop is named and has a state word in every phase.
        let phases: [Phase] = [.idle, .joining, .searching, .approval, .connecting, .tunnel, .browser,
                               .disconnected, .error, .fatal, .stopping]
        for phase in phases {
            for state in [NetworkState.unknown, .online, .offline, .captive, .stopped, .needsLogin, .missing, .degraded] {
                var net = NetworkSnapshot()
                net.internet = state
                net.tailscale = state
                let hops = StatusReadout(phase: phase, network: net).hops
                precondition(hops.count == 3 && Set(hops.map { $0.title.full }).count == 3, "Name each hop")
                precondition(hops.allSatisfy { !$0.title.full.isEmpty && !$0.word.full.isEmpty }, "Give each hop a state word")
            }
        }

        // The problem decides where the path breaks and what the bar shows.
        var history = LinkHistory()
        history.record(LinkStats.parse(testStats)!, at: 0)
        var net = NetworkSnapshot()
        net.internet = .online
        net.tailscale = .online
        var value = StatusReadout(phase: .tunnel, network: net, history: history)
        precondition(value.state == .good && value.bar == .number("13", "ms") && value.issue == nil)
        value.network.tailscale = .offline
        precondition(value.hops.map { $0.state } == [.good, .good, .broken] && value.state == .broken)
        precondition(value.bar == .mark("exclamationmark.triangle.fill", StatusReadout.tailscaleSymbol))
        value.network.internet = .offline
        precondition(value.hops[1].state == .broken && value.title == text("Internet is not replying", "인터넷 응답 없음"))
        // Turning Tailscale off is a choice. It is a break only while a device is watched.
        value.network = net
        value.network.tailscale = .stopped
        precondition(value.state == .good && value.hops[2].state == .unknown)
        value.peer.selected = true
        precondition(value.state == .broken && value.hops[2].state == .broken)
        value.peer = PeerReadout()
        // An unchecked connection is not a broken one.
        value.network = NetworkSnapshot()
        precondition(value.state == .good && value.hops[1].state == .unknown)

        // A phone that stops replying is a break at the first hop, whatever
        // the later hops said before. One miss is only a reading.
        func phone(_ replies: [Int], silence: TimeInterval = 0) -> StatusReadout {
            var history = LinkHistory()
            for (index, us) in replies.enumerated() {
                history.record(LinkStats.parse(testStats.replacingOccurrences(of: "12500", with: String(us)))!, at: Double(index * 3))
            }
            return StatusReadout(phase: .tunnel, network: net, history: history, silence: silence)
        }
        var quiet = phone([12500, 0])
        precondition(ReplyStats(quiet.history.replies).lost == 1 && quiet.reading == .timeout, "Count a missed check")
        precondition(quiet.state == .good && quiet.bar == .mark("xmark", nil) && quiet.hops[0].state == .attention)
        quiet = phone([12500, 0, 0, 0])
        precondition(ReplyStats(quiet.history.replies).lost == 3)
        precondition(quiet.issue == .phoneSilent && quiet.state == .broken && quiet.title != Phase.tunnel.title,
                     "A silent phone must not look connected")
        precondition(quiet.hops[0].state == .broken && !quiet.reachesPhone && quiet.suggestsRetry)
        precondition(quiet.bar == .mark("exclamationmark.triangle.fill", StatusReadout.phoneSymbol))
        quiet.network.internet = .offline
        quiet.peer.selected = true
        quiet.peer.latency = 18
        precondition(quiet.issue == .phoneSilent && quiet.hops[1].state == .unknown, "The first break decides")
        quiet.network.internet = .online
        quiet.network.lastInternet = quiet.now.addingTimeInterval(-11)
        precondition(quiet.hops[1].state == .unknown && quiet.hops[2].state == .unknown &&
                     quiet.hops[1].age == text("11s ago", "11초 전") && quiet.hops[1].word.full == text("Earlier: Connected", "이전: 연결됨"),
                     "Results from before the break must not look current")
        precondition(phone([12500, 0, 0, 12500]).state == .good, "A reply ends it")
        // Counters that expired, or never came, are not healthy. A new
        // connection has time for its first checks.
        for replies in [[], [12500], [12500, 0]] {
            let late = phone(replies, silence: LinkHistory.patience)
            precondition(late.issue == .noReport && late.state == .waiting && late.title != Phase.tunnel.title &&
                         late.hops[0].state == .waiting && late.hops[1].state == .unknown,
                         "A pause in the reports is no silent phone and not healthy either")
            precondition(late.bar == .mark("arrow.triangle.2.circlepath", nil) && !late.suggestsRetry)
        }
        precondition(phone([12500, 0, 0], silence: LinkHistory.patience).issue == .phoneSilent)
        precondition(phone([], silence: 3).issue == nil)
        var clock = LinkHistory(startedAt: 100)
        precondition(clock.silence(at: 103) == 3)
        clock.record(LinkStats.parse(testStats)!, at: 104)
        clock.expire(at: 114)
        precondition(clock.latest == nil && clock.silence(at: 114) == 10 && clock.replies.count == 2)

        // Offer Retry for a break or a slow path, and promise no password
        // only while the tunnel is up.
        let promise = text("No password is needed", "암호는 묻지 않습니다")
        var broken = StatusReadout(phase: .tunnel, network: net, history: history)
        precondition(!broken.suggestsRetry && !broken.note.contains(promise))
        broken.network.tailscale = .offline
        precondition(broken.suggestsRetry && broken.note.contains(promise))
        broken.network.internet = .offline
        precondition(broken.suggestsRetry && broken.note.contains(promise))
        broken.network = net
        broken.peer.selected = true
        broken.peer.latency = 238
        precondition(broken.suggestsRetry && broken.note.contains(promise))
        for state in [NetworkState.stopped, .needsLogin] {
            broken.network.tailscale = state
            precondition(broken.issue == .tailscaleDown && !broken.suggestsRetry && !broken.note.contains(promise),
                         "Retry cannot turn Tailscale on or sign in")
        }
        broken.network = net
        for phase in [Phase.idle, .searching, .approval, .connecting, .disconnected, .error, .fatal] {
            precondition(!StatusReadout(phase: phase, network: broken.network).note.contains(promise), "Promise only what is true")
        }

        // Only an explicit reading changes the route advice.
        value.network = net
        precondition(StatusReadout(phase: .tunnel, network: net).issue == nil)
        var bypass = LinkHistory()
        bypass.record(LinkStats.parse(testStats.replacingOccurrences(of: "\"primary\":true", with: "\"primary\":false"))!, at: 0)
        value.history = bypass
        precondition(value.issue == .bypass && value.hops[2].state == .attention)
        value.network.tailscale = .missing
        precondition(value.issue == nil)

        // One timeout is a reading. Two in a row are a break. Neither is a time.
        let now = Date()
        value = StatusReadout(phase: .tunnel, network: net, history: history)
        value.peer.selected = true
        value.peer.fresh = true
        value.peer.history = [PeerSample(result: .loss, path: nil, at: now)]
        precondition(value.reading == .timeout && value.bar == .mark("xmark", nil) && value.state == .good)
        value.peer.history.append(PeerSample(result: .loss, path: nil, at: now))
        precondition(value.issue == .deviceSilent && value.hops[2].state == .broken)

        // Only the chosen name gets shorter.
        let small = NSFont.systemFont(ofSize: 12)
        let long = Phrase("", name: "design-studio-workstation-seoul-second-floor", "까지 왕복").fitting(157, small)
        precondition(long.hasPrefix("design") && long.hasSuffix("…까지 왕복") &&
                     (long as NSString).size(withAttributes: [.font: small]).width <= 157)
        precondition(Phrase("To ", name: "nas").fitting(157, small) == "To nas" && Phrase("To ", name: "nas").fitting(1, small) == "To …")
        // The check has to notice a label that AppKit shortens.
        let label = NSTextField(labelWithString: "Whole Mac, now")
        label.lineBreakMode = .byTruncatingTail
        label.frame.size.width = ceil(label.cell!.cellSize.width) + 1
        precondition(clippedText(in: label).isEmpty)
        label.frame.size.width = label.cell!.cellSize.width - 0.4
        precondition(clippedText(in: label) == ["Whole Mac, now"])

        let request = ApprovalRequest("Phone identity changed. Mac 12CD-3456-78EF · 192.168.49.212 · Check both.")
        precondition(request?.notice == "Phone identity changed." && request?.code == "12CD-3456-78EF" &&
                     request?.address == "192.168.49.212")
        precondition(ApprovalRequest("Approve on your phone") == nil)

        // A changing number never changes the width of the menu bar item.
        let widths = [BarContent.number("8", "ms"), .number("888", "ms"), .number("3.1", "s"), .mark("ellipsis", nil),
                      .mark("exclamationmark.triangle.fill", "globe")].map { BarArt.image($0).size.width }
        precondition(Set(widths).count == 1 && BarArt.image(.quiet).size.width < widths[0])
        precondition(BarArt.image(.number("8", "ms"), compact: true).size.width == BarArt.glyph.width)
        precondition(BarArt.image(.number("8", "ms")).isTemplate)
        // Draw them. Every state leaves ink beside the glyph.
        for content in [BarContent.number("8", "ms"), .mark("xmark", nil), .mark("exclamationmark.triangle.fill", "globe")] {
            let image = BarArt.image(content), size = image.size
            let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(size.width), pixelsHigh: Int(size.height),
                                          bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                          colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
            NSGraphicsContext.saveGraphicsState()
            NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
            image.draw(in: NSRect(origin: .zero, size: size))
            NSGraphicsContext.restoreGraphicsState()
            func ink(_ columns: Range<Int>) -> Bool {
                columns.contains { x in (0..<bitmap.pixelsHigh).contains { (bitmap.colorAt(x: x, y: $0)?.alphaComponent ?? 0) > 0.5 } }
            }
            precondition(ink(0..<17) && ink(21..<bitmap.pixelsWide), "The menu bar item must draw \(content)")
        }
    }
}
