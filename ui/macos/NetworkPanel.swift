import AppKit

// The state of one place on the way out. A place that is fine keeps its own
// symbol. Any other state has a mark, so color never carries it alone.
enum HopState {
    case good, attention, broken, waiting, unknown

    var mark: String? {
        switch self {
        case .good, .unknown: return nil
        case .attention: return "exclamationmark"
        case .broken: return "xmark"
        case .waiting: return "ellipsis"
        }
    }

    var color: NSColor {
        switch self {
        case .good: return .systemGreen
        case .attention: return .systemOrange
        case .broken: return .systemRed
        case .waiting: return .systemBlue
        case .unknown: return .labelColor.withAlphaComponent(0.1)
        }
    }
}

// A name that people or networks chose, with words before it. If the place is
// too small, only the name gets shorter.
struct Phrase: Equatable {
    var before = ""
    var name = ""

    init(_ words: String) { before = words }

    init(_ before: String, name: String) {
        self.before = before
        self.name = name
    }

    var full: String { before + name }

    func fitting(_ width: CGFloat, _ font: NSFont) -> String {
        func fits(_ string: String) -> Bool { (string as NSString).size(withAttributes: [.font: font]).width <= width }
        guard !name.isEmpty, !fits(full) else { return full }
        var short = name
        while !short.isEmpty {
            short.removeLast()
            let string = before + short.trimmingCharacters(in: .whitespaces) + "…"
            if fits(string) { return string }
        }
        return before + "…"
    }
}

// One place on the way out: the phone, the Internet, then Tailscale.
struct Hop {
    let symbol: String
    let title: Phrase
    let state: HopState
    // VoiceOver always reads the word. People see a result only if it adds
    // something to the symbol, the title and the large number.
    let word: String
    var result = Phrase("")

    var spoken: String {
        [title.full, word, result.full == word ? "" : result.full].filter { !$0.isEmpty }.joined(separator: " ")
    }
}

enum Reading: Equatable {
    case reply(Int), waiting, timeout, missing

    static let late = 200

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

    // Timeouts at the end of the history. One is slow, two are a break.
    var losses: Int { fresh ? history.reversed().prefix { $0.result == .loss }.count : 0 }

    // A path is slow as long as half of the replies are late, so that a fast one
    // in between does not change the title every few seconds.
    var slow: Bool {
        if losses > 0 || (latency ?? 0) >= Reading.late { return true }
        let late = history.filter {
            if case let .reply(ms, _) = $0.result { return ms >= Reading.late }
            return $0.result == .loss
        }
        return fresh && history.count >= 4 && late.count * 2 >= history.count
    }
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

// Connect and the dialogs say what is wrong first and what helps after it.
struct Problem {
    private(set) var title = text("Not connected", "연결 안 됨")
    private(set) var help: String

    // The title has one line in the menu. A longer sentence stays below it.
    init(_ message: String) {
        help = message
        let end = message.range(of: ". ")
        let first = message[..<(end?.lowerBound ?? message.endIndex)].trimmingCharacters(in: CharacterSet(charactersIn: "."))
        guard !first.isEmpty, (first as NSString).size(withAttributes: [.font: NSFont.systemFont(ofSize: 14, weight: .semibold)]).width <= 284
        else { return }
        title = first
        help = end.map { String(message[$0.upperBound...]) } ?? ""
    }
}

// Everything the menu bar item, the menu and the details window show at one
// moment. The views only place these values.
struct StatusReadout {
    enum Issue {
        case phoneSilent, noReport, internetDown, signIn, tailscaleDown, deviceSilent, waiting, bypass
        case crowded, phoneSlow, internetSlow, deviceSlow
    }

    static let phoneSymbol = "iphone", internetSymbol = "globe", tailscaleSymbol = "circle.grid.3x3.fill"

    var phase: Phase
    var detail = ""
    var network = NetworkSnapshot()
    var history = LinkHistory()
    var silence: TimeInterval = 0
    var peer = PeerReadout()
    var recovering = false
    var prompt = Session.Prompt.expected

    var connected: Bool { phase == .tunnel }
    var approval: ApprovalRequest? { phase == .approval ? ApprovalRequest(detail) : nil }
    var samples: [PeerSample] { peer.selected ? peer.history : history.replies }

    private var phoneMs: Int? {
        guard let row = history.latest, row.phoneUs > 0 else { return nil }
        return max(1, Int((Double(row.phoneUs) / 1000).rounded()))
    }

    // The rule for both the phone and a selected device: one missed check is
    // slow, two in a row are a break.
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

    var readingHelp: String {
        peer.selected ? text("Round trip to \(peer.name), measured every 5 seconds", "\(peer.name)까지 왕복 시간, 5초마다 측정") :
            text("Round trip to your phone, measured every 3 seconds", "휴대폰까지 왕복 시간, 3초마다 측정")
    }

    // MARK: hops

    // Without a connection there is no way out to show, unless Connect names
    // the phone as the reason. A device that the person chose is measured all
    // the same.
    func hops(detail: Bool = false) -> [Hop] {
        let last = tailscaleHop(detail).map { [$0] } ?? []
        guard hasPath else { return peer.selected ? last : [] }
        return ([phoneHop, internetHop] + last).map { hop in
            var row = hop
            if hop.symbol == troubledPlace { row.result = Phrase("") }
            return row
        }
    }

    private var hasPath: Bool { connected || lostPhone }

    private var lostPhone: Bool {
        recovering && phase == .disconnected && [text("Lost contact with the phone.", "휴대폰과 연결이 끊겼습니다."),
                                                 text("Phone not found.", "휴대폰을 찾지 못했습니다.")].contains { detail.hasPrefix($0) }
    }

    // The place that the title already names.
    private var troubledPlace: String? {
        switch issue {
        case .phoneSilent: return Self.phoneSymbol
        case .internetDown, .signIn: return Self.internetSymbol
        case .tailscaleDown, .deviceSilent: return Self.tailscaleSymbol
        default: return nil
        }
    }

    private static let working = text("Connected", "연결됨"), slow = text("Slow", "느림"),
                       checking = text("Checking", "확인 중"), silent = text("No reply", "응답 없음"),
                       signIn = text("Sign-in needed", "로그인 필요"), unknown = text("Unknown", "알 수 없음")

    private var phoneHop: Hop {
        func hop(_ state: HopState, _ word: String, _ result: String = "") -> Hop {
            Hop(symbol: Self.phoneSymbol, title: Phrase(text("Phone", "휴대폰")), state: state, word: word, result: Phrase(result))
        }
        if phoneSilent || lostPhone { return hop(lostPhone ? .attention : .broken, Self.silent, Self.silent) }
        if noReport { return hop(.waiting, Self.checking) }
        // The large number is about the phone unless a device is selected.
        let shown = Reading.timeout.label
        if history.misses > 0 { return hop(.attention, shown, peer.selected ? shown : "") }
        guard let ms = phoneMs else { return hop(.waiting, Self.checking) }
        return hop(ms >= Reading.late ? .attention : .good, ms >= Reading.late ? Self.slow : Self.working,
                   peer.selected ? Reading.reply(ms).label : "")
    }

    // Both test sites are far below this on a good mobile network. If only one
    // of them is slow, it is that site.
    private var internetSlow: Bool {
        network.internet == .online && network.internetChecks.count > 1 && network.internetChecks.allSatisfy { $0.elapsedMs >= 500 }
    }

    // What the later places showed came over a path that is not there while
    // the phone does not answer.
    var reachesPhone: Bool { connected && !phoneSilent && !noReport }

    private var internetHop: Hop {
        func hop(_ state: HopState, _ word: String, named: Bool = false) -> Hop {
            Hop(symbol: Self.internetSymbol, title: Phrase(text("Internet", "인터넷")), state: state, word: word,
                result: Phrase(named ? word : ""))
        }
        guard reachesPhone else { return hop(.unknown, Self.unknown) }
        if network.checkingInternet && network.lastInternet == nil { return hop(.waiting, Self.checking) }
        switch network.internet {
        case .online: return hop(internetSlow ? .attention : .good, internetSlow ? Self.slow : Self.working)
        case .degraded: return hop(.attention, text("Partly working", "일부만 응답"), named: true)
        case .captive: return hop(.attention, Self.signIn, named: true)
        case .offline: return hop(.broken, Self.silent, named: true)
        default: return hop(.unknown, text("Not checked", "확인 전"), named: true)
        }
    }

    private func tailscaleHop(_ detail: Bool) -> Hop? {
        func hop(_ state: HopState, _ word: String, _ result: Phrase = Phrase("")) -> Hop {
            Hop(symbol: Self.tailscaleSymbol, title: hasPath ? Phrase("Tailscale") : Phrase("", name: peer.name),
                state: state, word: word, result: result)
        }
        func named(_ state: HopState, _ word: String) -> Hop { hop(state, word, Phrase(word)) }
        guard network.tailscale != .missing else { return nil }
        guard !hasPath || reachesPhone else { return hop(.unknown, Self.unknown) }
        switch network.tailscale {
        case .offline: return named(.broken, text("Offline", "연결 끊김"))
        case .stopped: return named(peer.selected ? .broken : .unknown, text("Off", "꺼짐"))
        case .needsLogin: return named(peer.selected ? .broken : .attention, Self.signIn)
        default: break
        }
        guard peer.selected else {
            switch network.tailscale {
            case .online where history.latest?.primary == false:
                return named(.attention, text("Other connection", "다른 연결 사용"))
            case .online: return hop(.good, Self.working)
            case .degraded: return named(.attention, text("Has a warning", "경고 있음"))
            default: return hop(.waiting, Self.checking)
            }
        }
        // While connected the large number is about this device.
        let time = Phrase(connected ? "" : reading.label)
        switch reading {
        case let .reply(ms):
            let route = peer.relay.map { Phrase("DERP ", name: $0) } ?? Phrase(detail && peer.direct ? text("Direct", "직접 연결") : "")
            return hop(ms >= Reading.late ? .attention : .good, ms >= Reading.late ? Self.slow : Self.working, connected ? route : time)
        case .waiting: return hop(.waiting, Self.checking, time)
        case .timeout: return peer.losses > 1 ? named(.broken, Self.silent) : hop(.attention, reading.label, time)
        case .missing: return hop(.waiting, Self.checking)
        }
    }

    // MARK: verdict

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
        if let row = history.latest, row.active * 10 >= row.limit * 9 { return .crowded }
        if history.misses > 0 || (phoneMs ?? 0) >= Reading.late { return .phoneSlow }
        if internetSlow { return .internetSlow }
        if peer.selected && peer.slow { return .deviceSlow }
        return nil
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

    // The state in a few words. A problem replaces it.
    var title: String {
        if recovering && phase != .approval { return text("Reconnecting", "다시 연결 중") }
        switch phase {
        case .idle: return text("Not connected", "연결 안 됨")
        case .joining: return text("Joining Wi-Fi", "Wi-Fi 연결 중")
        case .searching: return detail.isEmpty ? text("Looking for your phone", "휴대폰 찾는 중") : text("Phone not found", "휴대폰을 찾지 못함")
        case .approval: return text("Allow on your phone", "휴대폰에서 승인하세요")
        case .connecting: return prompt == .expected ? text("Allow zRelay-Connect", "zRelay-Connect를 허용하세요") : text("Connecting", "연결 중")
        case .disconnected, .error, .fatal: return Problem(detail).title
        case .stopping: return text("Disconnecting", "연결 해제 중")
        case .tunnel: break
        }
        switch issue {
        case .phoneSilent: return text("Phone is not replying", "휴대폰 응답 없음")
        case .noReport: return text("Checking the connection", "연결 확인 중")
        case .internetDown: return text("Internet is not replying", "인터넷 응답 없음")
        case .signIn: return text("Internet needs sign-in", "인터넷 로그인 필요")
        case .tailscaleDown: return text("Tailscale is not connected", "Tailscale 연결 끊김")
        case .deviceSilent: return text("Device is not replying", "기기 응답 없음")
        case .crowded: return text("Too many connections", "연결이 너무 많음")
        case .phoneSlow, .internetSlow, .deviceSlow, .waiting: return Self.slow
        case .bypass, nil: return Self.working
        }
    }

    // One sentence, and only if the person has to do something.
    var note: String {
        switch phase {
        case .approval:
            // Never hide the values to compare, however Connect words them.
            guard let request = approval else { return detail.replacingOccurrences(of: " · ", with: "\n") }
            return [request.notice, text("Allow only if both match.", "둘 다 같을 때만 승인하세요.")]
                .filter { !$0.isEmpty }.joined(separator: " ")
        case .connecting where prompt == .expected:
            return text("The permission lasts until you disconnect.", "허용한 권한은 연결을 해제할 때까지 유지됩니다.")
        case .searching, .disconnected, .error, .fatal:
            let help = recovering || phase == .searching ?
                detail.range(of: ". ").map { String(detail[$0.upperBound...]) } ?? detail : Problem(detail).help
            return help == text("Trying again.", "다시 시도하고 있습니다.") ? "" : help
        case .idle, .joining, .connecting, .stopping: return ""
        case .tunnel: break
        }
        switch issue {
        case .internetDown: return text("Check mobile data on the phone, then retry.", "휴대폰의 모바일 데이터를 확인한 뒤 다시 시도하세요.")
        case .signIn: return text("Sign in to the network on the phone.", "휴대폰에서 네트워크에 로그인하세요.")
        case .tailscaleDown:
            if network.tailscale == .needsLogin { return text("Sign in to Tailscale on this Mac.", "이 Mac에서 Tailscale에 로그인하세요.") }
            if network.tailscale == .stopped { return text("Turn on Tailscale on this Mac.", "이 Mac에서 Tailscale을 켜세요.") }
            return text("Retry if Tailscale stays offline.", "계속 끊겨 있으면 다시 시도하세요.")
        case .deviceSilent: return text("Check that the other device is on, or retry.", "상대 기기가 켜져 있는지 확인하거나 다시 시도하세요.")
        case .bypass:
            return text("Turn off Ethernet or the other connection so that Tailscale uses the phone.",
                        "Tailscale이 휴대폰을 쓰도록 이더넷 같은 다른 연결을 끄세요.")
        case .crowded: return text("Pause apps that use a lot of traffic.", "통신량이 많은 앱을 잠시 멈추세요.")
        case .phoneSlow:
            // One missed check has too many possible reasons for advice.
            return history.misses > 0 ? "" : text("In zRelay on the phone, turn on “Keep the screen on, dimmed”.",
                        "휴대폰의 zRelay에서 ‘화면을 켠 채 어둡게’를 켜세요.")
        case .internetSlow:
            return text("Pause large uploads, or move the phone to a better signal.", "큰 업로드를 잠시 멈추거나 휴대폰을 신호가 좋은 곳으로 옮기세요.")
        case .phoneSilent, .noReport, .deviceSlow, .waiting, nil: return ""
        }
    }

    // What fills the space for the largest element.
    enum Hero: Equatable {
        case number(String, unit: String)
        case words(String)
        case approval(ApprovalRequest)
        case none
    }

    var hero: Hero {
        if let request = approval { return .approval(request) }
        guard connected else { return .none }
        switch (reading, issue) {
        case (.timeout, .phoneSilent), (.timeout, .deviceSilent), (.timeout, .noReport), (.missing, .noReport): return .none
        case (.timeout, _): return .words(reading.number)
        case (.missing, _): return .words(text("Measuring", "측정 중"))
        default: return .number(reading.number, unit: reading.unit)
        }
    }

    // MARK: menu bar

    var bar: BarContent {
        let alert = "exclamationmark.triangle.fill"
        switch phase {
        case .idle, .stopping: return .quiet
        case .approval: return .mark("key.fill", nil)
        case .error, .fatal: return .mark(alert, nil)
        case .tunnel: break
        default: return .mark(recovering || phase == .disconnected ? "arrow.triangle.2.circlepath" : "ellipsis", nil)
        }
        if let place = troubledPlace { return .mark(alert, place) }
        if issue == .noReport { return .mark("arrow.triangle.2.circlepath", nil) }
        return reading == .timeout ? .mark("xmark", nil) : .number(reading.number, reading.unit)
    }

    // One fact per line, for VoiceOver and the tooltip. The number is here even
    // if there is room for the symbol only.
    var summary: String {
        let measured = connected && ![.missing, .timeout].contains(reading) ? (peer.selected ? peer.name : text("Phone", "휴대폰")) + " " + reading.label : ""
        return (["zRelay", title, note, measured] + hops().map { $0.spoken }).filter { !$0.isEmpty }.joined(separator: "\n")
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

// Each column is one attempt, newest on the right. A timeout is a cross and an
// unknown attempt is a dot, so neither can pass for a fast reply.
@MainActor
final class ReplyStrip: NSView {
    private let detail: Bool
    private let clock = DateFormatter()
    private(set) var samples: [PeerSample] = []
    override var isFlipped: Bool { true }

    init(detail: Bool) {
        self.detail = detail
        super.init(frame: .zero)
        clock.dateFormat = "mm:ss"
        setAccessibilityElement(true)
        setAccessibilityRole(.image)
        setAccessibilityLabel(text("Recent replies, oldest first", "최근 응답, 오래된 순서"))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ values: [PeerSample]) {
        samples = Array(values.suffix(10))
        let list = samples.map { sample -> String in
            let result: String
            switch sample.result {
            case let .reply(ms, _): result = Reading.reply(ms).label
            case .loss: result = Reading.timeout.label
            case .unknown: result = text("no result", "결과 없음")
            }
            return clock.string(from: sample.at) + " " + result
        }.joined(separator: "\n")
        setAccessibilityValue(list)
        if toolTip != list { toolTip = list }
        needsDisplay = true
    }

    override func draw(_ rect: NSRect) {
        let slot = bounds.width / 10, bar = detail ? 20 : slot - 3
        let top: CGFloat = detail ? 14 : 0, base = bounds.height - 1
        let peak = CGFloat(max(40, samples.reduce(0) { high, sample in
            if case let .reply(ms, _) = sample.result { return max(high, ms) }
            return high
        }))
        NSColor.labelColor.withAlphaComponent(0.15).setFill()
        NSRect(x: 0, y: base, width: bounds.width, height: 1).fill()
        for (index, sample) in samples.enumerated() {
            let center = slot * (CGFloat(10 - samples.count + index) + 0.5)
            let latest = index == samples.count - 1
            switch sample.result {
            case let .reply(ms, _):
                let height = max(2, (base - top) * CGFloat(ms) / peak)
                (ms >= 1000 ? NSColor.systemRed : ms >= 200 ? .systemOrange :
                    .labelColor.withAlphaComponent(latest ? 0.75 : 0.35)).setFill()
                NSRect(x: center - bar / 2, y: base - height, width: bar, height: height).fill()
                // The large number shows the newest one.
                guard detail, !latest else { continue }
                let label = (ms >= 1000 ? String(format: "%.1fs", Double(ms) / 1000) : String(ms)) as NSString
                let style: [NSAttributedString.Key: Any] = [.font: NSFont.monospacedDigitSystemFont(ofSize: 11, weight: .regular),
                                                            .foregroundColor: NSColor.labelColor]
                let area = label.size(withAttributes: style)
                label.draw(at: NSPoint(x: center - area.width / 2, y: base - height - area.height), withAttributes: style)
            case .loss:
                drawSymbol("xmark", center: NSPoint(x: center, y: base - 8), point: detail ? 11 : 8, weight: .bold, color: .systemRed)
            case .unknown:
                NSColor.secondaryLabelColor.setFill()
                NSRect(x: center - 1.5, y: base - 6, width: 3, height: 3).fill()
            }
        }
    }
}

@MainActor
private func label(_ font: NSFont, _ string: String = "", right: Bool = false) -> NSTextField {
    let field = NSTextField(labelWithString: string)
    field.font = font
    field.alignment = right ? .right : .left
    field.lineBreakMode = .byTruncatingTail
    return field
}

// One place on the way out, joined to its neighbours by a line. VoiceOver
// reads the row as a whole, with the word that a fine place does not show.
@MainActor
private final class HopRow: NSView {
    private let name: NSTextField
    private let result: NSTextField
    private let circle: CGFloat
    private var hop: Hop?
    private var ends = (first: true, last: true)
    override var isFlipped: Bool { true }

    init(detail: Bool) {
        circle = detail ? 28 : 22
        name = label(.systemFont(ofSize: detail ? 14 : 13))
        result = label(.monospacedDigitSystemFont(ofSize: detail ? 14 : 13, weight: .regular), right: true)
        super.init(frame: .zero)
        addSubview(name)
        addSubview(result)
        setAccessibilityElement(true)
        setAccessibilityRole(.staticText)
        [name, result].forEach { $0.setAccessibilityElement(false) }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func show(_ hop: Hop, first: Bool, last: Bool) {
        self.hop = hop
        ends = (first, last)
        setAccessibilityValue(hop.spoken)
        let start = circle + 8, room = bounds.width - start, height: CGFloat = 18, y = (bounds.height - height) / 2
        // A label keeps two points on each side of its text.
        func fit(_ field: NSTextField, _ phrase: Phrase, _ width: CGFloat) -> CGFloat {
            field.stringValue = phrase.fitting(width - 5, field.font!)
            field.toolTip = field.stringValue == phrase.full ? nil : phrase.full
            return phrase.full.isEmpty ? 0 : min(width, ceil(field.cell!.cellSize.width))
        }
        let taken = fit(result, hop.result, room * 0.65)
        result.frame = NSRect(x: bounds.width - taken + 2, y: y, width: taken, height: height)
        let left = fit(name, hop.title, room - taken - 4)
        name.frame = NSRect(x: start, y: y, width: left, height: height)
        needsDisplay = true
    }

    override func draw(_ rect: NSRect) {
        guard let hop = hop else { return }
        let middle = bounds.height / 2, gap = circle / 2 + 1
        NSColor.labelColor.withAlphaComponent(0.2).setFill()
        if !ends.first { NSRect(x: circle / 2 - 1, y: 0, width: 2, height: middle - gap).fill() }
        if !ends.last { NSRect(x: circle / 2 - 1, y: middle + gap, width: 2, height: middle - gap).fill() }
        hop.state.color.setFill()
        NSBezierPath(ovalIn: NSRect(x: 0, y: middle - circle / 2, width: circle, height: circle)).fill()
        drawSymbol(hop.state.mark ?? hop.symbol, center: NSPoint(x: circle / 2, y: middle), point: circle * 0.5,
                   color: hop.state == .unknown ? .secondaryLabelColor : .white)
    }
}

// Rows of a name with one or two values.
@MainActor
private final class FactGroup: NSView {
    private static let rowHeight: CGFloat = 21, column: CGFloat = 100
    private let values: [[NSTextField]]
    override var isFlipped: Bool { true }

    // Columns are the headings of two values. Without them there is one.
    init(width: CGFloat, title: String, columns: [String] = [], rows: [String]) {
        let font = NSFont.systemFont(ofSize: 12), digits = NSFont.monospacedDigitSystemFont(ofSize: 12, weight: .regular)
        values = rows.map { _ in (0..<max(1, columns.count)).map { _ in label(digits, right: true) } }
        super.init(frame: NSRect(x: 0, y: 0, width: width, height: CGFloat(rows.count + 1) * Self.rowHeight))
        func place(_ field: NSTextField, _ x: CGFloat, _ row: Int, _ width: CGFloat) {
            field.frame = NSRect(x: x, y: CGFloat(row) * Self.rowHeight, width: width, height: 17)
            addSubview(field)
        }
        func edge(_ index: Int) -> CGFloat { width - Self.column * CGFloat(max(1, columns.count) - index) }
        place(label(.systemFont(ofSize: 12, weight: .semibold), title), -2, 0, columns.isEmpty ? width : edge(0))
        for (index, name) in columns.enumerated() { place(label(font, name, right: true), edge(index), 0, Self.column + 2) }
        for (index, name) in rows.enumerated() {
            let heading = label(font, name)
            let room = ceil(heading.cell!.cellSize.width)
            place(heading, -2, index + 1, room)
            for (column, value) in values[index].enumerated() {
                value.isSelectable = true
                value.setAccessibilityLabel(columns.isEmpty ? name : name + " " + columns[column])
                let x = columns.isEmpty ? room : edge(column)
                place(value, x, index + 1, columns.isEmpty ? width - room + 2 : Self.column + 2)
            }
        }
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ rows: [[String]]) {
        for (field, string) in zip(values.joined(), rows.joined()) where field.stringValue != string { field.stringValue = string }
    }
}

@MainActor
final class ActionButton: NSButton {
    var onPress: (() -> Void)?

    convenience init(_ title: String) {
        self.init(title: title, target: nil, action: nil)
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

// Everything that a person can read or hear below a view.
@MainActor
func readableText(in root: NSView) -> [String] {
    guard !root.isHidden else { return [] }
    let own = [(root as? NSTextField)?.stringValue, (root as? NSTextField)?.placeholderString, (root as? NSButton)?.title, root.toolTip,
               root.accessibilityLabel(), root.accessibilityValue() as? String]
    let list = (root as? NSPopUpButton)?.itemArray.flatMap { [$0.title, $0.toolTip] } ?? []
    return (own + list).compactMap { $0 }.filter { !$0.isEmpty } + root.subviews.flatMap { readableText(in: $0) }
}

// Two facts are two elements, not one text with a separator.
func isJoined(_ string: String) -> Bool { [" · ", " | ", " / "].contains { string.contains($0) } }

@MainActor
private final class FlippedView: NSView {
    override var isFlipped: Bool { true }
}

// The compact form sits at the top of the menu. The detailed form is a window
// with the same summary first and all measurements below it.
@MainActor
final class NetworkPanel {
    let view: NSView
    var onPrimary: (() -> Void)?
    var onRefresh: (() -> Void)?
    var onDisconnect: (() -> Void)?
    var onMenu: ((NSView) -> Void)?
    private let detail: Bool
    private let inset: CGFloat
    private let full: CGFloat
    private let page = FlippedView()
    private let title: NSTextField
    private let note = NSTextField(wrappingLabelWithString: "")
    private let number: NSTextField
    private let device: NSTextField
    private let average: NSTextField
    private let strip: ReplyStrip
    private let codeTitle: NSTextField
    private let code: NSTextField
    private let addressTitle: NSTextField
    private let address: NSTextField
    private let rows: [HopRow]
    private var sites: FactGroup?
    private var tunnelFacts: [FactGroup] = []
    private let primary = ActionButton("")
    private let refresh = ActionButton(text("Refresh", "새로 고침"))
    private let disconnect = ActionButton(text("Disconnect", "연결 해제"))
    private let more = ActionButton(text("Menu", "메뉴"))
    private static let barHeight: CGFloat = 52
    private var numberSize: CGFloat { detail ? 52 : 34 }
    // The open menu cannot give back height, so it only grows until it closes.
    var menuOpen = false

    init(detail: Bool = false) {
        self.detail = detail
        let width: CGFloat = detail ? 500 : 320
        inset = detail ? 24 : 16
        full = width - inset * 2
        let small = NSFont.systemFont(ofSize: 12), values = NSFont.monospacedSystemFont(ofSize: detail ? 21 : 15, weight: .semibold)
        title = label(.systemFont(ofSize: detail ? 19 : 14, weight: .semibold))
        number = label(small)
        device = label(small)
        average = label(small, right: true)
        strip = ReplyStrip(detail: detail)
        codeTitle = label(small, text("Device code", "기기 코드"))
        code = label(values)
        addressTitle = label(small, "IP")
        address = label(values)
        rows = (0..<3).map { _ in HopRow(detail: detail) }
        note.font = .systemFont(ofSize: detail ? 13 : 12)
        page.frame.size.width = width
        [title, note, number, device, average, strip, codeTitle, code, addressTitle, address].forEach(page.addSubview)
        rows.forEach(page.addSubview)
        title.frame = NSRect(x: inset - 2, y: detail ? 18 : 11, width: full + 4, height: detail ? 27 : 20)

        guard detail else {
            view = page
            describe()
            return
        }
        let sites = FactGroup(width: full, title: text("Internet check", "인터넷 확인"), columns: ["", ""], rows: ["Google", "Cloudflare"])
        let left: CGFloat = 240, gap: CGFloat = 36
        tunnelFacts = [
            FactGroup(width: full, title: text("Traffic", "통신량"), columns: [text("Download", "다운로드"), text("Upload", "업로드")],
                      rows: ["zRelay", text("zRelay, total", "zRelay 누적"), text("Whole Mac", "Mac 전체")]),
            FactGroup(width: left, title: text("Connection", "연결"),
                      rows: [text("Phone address", "휴대폰 주소"), text("Tunnel interface", "터널 인터페이스"), text("Wi-Fi interface", "Wi-Fi 인터페이스"),
                             text("IPv4 default route", "IPv4 기본 경로"), text("Transport", "전송 방식")]),
            FactGroup(width: full - left - gap, title: text("Open connections", "열린 연결"),
                      rows: ["TCP", "UDP", text("Limit", "한도"), "DNS", text("Opening", "여는 중"), text("Delayed so far", "누적 지연")])
        ]
        self.sites = sites
        ([sites] + tunnelFacts).forEach(page.addSubview)
        page.frame.size.height = 400
        let container = FlippedView(frame: NSRect(x: 0, y: 0, width: width, height: page.frame.height + Self.barHeight))
        view = container
        let scroll = NSScrollView(frame: page.frame)
        scroll.documentView = page
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = true
        scroll.scrollerStyle = .overlay
        scroll.autohidesScrollers = true
        scroll.autoresizingMask = [.width, .height]
        container.addSubview(scroll)
        let line = NSBox(frame: NSRect(x: 0, y: page.frame.height, width: width, height: 1))
        line.boxType = .separator
        line.autoresizingMask = [.width, .minYMargin]
        container.addSubview(line)
        for button in [primary, disconnect, refresh, more] {
            button.frame = button.frame(forAlignmentRect: NSRect(x: inset, y: page.frame.height + 14, width: 80, height: 24))
            button.autoresizingMask = [.minYMargin]
            container.addSubview(button)
        }
        disconnect.isHidden = true
        describe()
        primary.onPress = { [weak self] in self?.onPrimary?() }
        refresh.onPress = { [weak self] in self?.onRefresh?() }
        disconnect.onPress = { [weak self] in self?.onDisconnect?() }
        more.onPress = { [weak self] in
            guard let self = self else { return }
            self.onMenu?(self.more)
        }
    }

    // The size that shows everything without scrolling.
    var fittingSize: NSSize {
        NSSize(width: page.frame.width, height: page.frame.height + (detail ? Self.barHeight : 0))
    }

    private func describe() {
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

    // Nothing to show is empty: neither a dash nor a zero.
    static func bytes(_ count: Double?) -> String {
        guard var value = count, value.isFinite, value >= 0.5 else { return "" }
        let units = ["B", "KB", "MB", "GB", "TB"]
        var i = 0
        while value >= 999.5 && i + 1 < units.count { value /= 1000; i += 1 }
        return String(format: i > 0 && value < 99.95 ? "%.1f" : "%.0f", value) + " " + units[i]
    }

    static func rate(_ perSecond: Double?) -> String {
        let count = bytes(perSecond)
        return count.isEmpty ? "" : count + "/s"
    }

    private func set(_ field: NSTextField, _ string: String) {
        if field.stringValue != string { field.stringValue = string }
    }

    func update(_ value: StatusReadout) {
        let connected = value.connected, selected = connected && value.peer.selected
        var y = title.frame.maxY
        set(title, value.title)
        set(note, value.note)
        show(value.hero, top: y)
        number.toolTip = value.readingHelp
        number.setAccessibilityLabel(value.readingHelp)
        strip.isHidden = !connected
        device.isHidden = !selected
        average.isHidden = !connected || !detail
        if connected {
            strip.update(value.samples)
            let height: CGFloat = detail ? 80 : 32, width: CGFloat = detail ? 290 : 104
            strip.frame = NSRect(x: inset + full - width, y: y + (detail ? 0 : 7), width: width, height: height)
            y += detail ? 68 : 44
            let caption = NSRect(x: inset - 2, y: y, width: full + 4, height: 16)
            device.frame = caption
            device.stringValue = Phrase("", name: value.peer.name).fitting(full - (detail ? strip.frame.width + 10 : 0), device.font!)
            device.toolTip = value.peer.name
            average.frame = caption.offsetBy(dx: 0, dy: strip.frame.maxY + 6 - y)
            set(average, averageReply(value.samples).map { text("Average ", "평균 ") + Reading.reply($0).label } ?? "")
            y = max(selected ? device.frame.maxY : y, detail ? average.frame.maxY : 0)
        }
        // While connected the sentence has its own place, so that a problem
        // moves nothing.
        let room = NSRect(x: 0, y: 0, width: full + 4, height: 10_000)
        let height = connected ? (detail ? 34 : 32) : value.note.isEmpty ? 0 : ceil(note.cell!.cellSize(forBounds: room).height)
        note.frame = NSRect(x: inset - 2, y: y + (connected ? 8 : 4), width: full + 4, height: height)
        y = height == 0 ? y : note.frame.maxY
        if case .approval = value.hero {
            let split = inset + full / 2 + 4
            for (name, field, x) in [(codeTitle, code, inset), (addressTitle, address, split)] {
                name.frame = NSRect(x: x - 2, y: y + 12, width: full / 2, height: 16)
                field.frame = NSRect(x: x - 2, y: y + 28, width: full / 2 + 2, height: detail ? 28 : 21)
            }
            y = code.frame.maxY
        }
        y += connected ? 4 : 8
        let hops = value.hops(detail: detail)
        for (index, row) in rows.enumerated() {
            row.isHidden = index >= hops.count
            guard !row.isHidden else { continue }
            row.frame = NSRect(x: inset, y: y, width: full, height: detail ? 40 : 32)
            row.show(hops[index], first: index == 0, last: index == hops.count - 1)
            y = row.frame.maxY
        }
        if detail { y = place(value, below: y) }
        y += detail ? 20 : 6
        page.frame.size.height = menuOpen ? max(page.frame.height, y) : y
    }

    private func show(_ hero: StatusReadout.Hero, top: CGFloat) {
        for view in [codeTitle, code, addressTitle, address, number] { view.isHidden = true }
        func write(_ string: String, _ font: NSFont, unit: String = "") {
            let label = NSMutableAttributedString(string: string, attributes: [.font: font, .foregroundColor: NSColor.labelColor])
            if !unit.isEmpty {
                label.append(NSAttributedString(string: " " + unit, attributes: [
                    .font: NSFont.systemFont(ofSize: numberSize * 0.45, weight: .medium), .foregroundColor: NSColor.labelColor]))
            }
            number.isHidden = false
            // Words rest on the same baseline as the number.
            number.frame = NSRect(x: inset - 3, y: top + 4 + (numberSize - font.pointSize) * 0.967, width: full - (detail ? 290 : 104),
                                  height: detail ? 62 : 40)
            if number.attributedStringValue != label { number.attributedStringValue = label }
        }
        switch hero {
        case let .number(string, unit): write(string, .monospacedDigitSystemFont(ofSize: numberSize, weight: .semibold), unit: unit)
        case let .words(string): write(string, .systemFont(ofSize: numberSize * (detail ? 0.5 : 0.6), weight: .semibold))
        case let .approval(request):
            for view in [codeTitle, code, addressTitle, address] { view.isHidden = false }
            set(code, request.code)
            set(address, request.address)
        case .none: break
        }
    }

    private func place(_ value: StatusReadout, below top: CGFloat) -> CGFloat {
        let net = value.network, row = value.history.latest
        var y = top
        // Without a connection the checks answer only if the person asked.
        let checked = value.connected || net.checkingInternet || net.lastInternet != nil
        sites?.isHidden = !checked
        if checked, let sites = sites {
            sites.setFrameOrigin(NSPoint(x: inset, y: y + 14))
            sites.update((0..<2).map { index in
                // Results from before a break must not look current.
                guard net.internetChecks.indices.contains(index), value.reachesPhone || !value.connected else {
                    return ["", net.checkingInternet ? text("Checking", "확인 중") : text("Not checked", "확인 전")]
                }
                let result = net.internetChecks[index]
                return [result.code == 0 ? text("No reply", "응답 없음") : "HTTP \(result.code)", Reading.reply(result.elapsedMs).label]
            })
            y = sites.frame.maxY
        }
        tunnelFacts.forEach { $0.isHidden = !value.connected }
        guard value.connected else { return y }
        tunnelFacts[0].setFrameOrigin(NSPoint(x: inset, y: y + 14))
        tunnelFacts[1].setFrameOrigin(NSPoint(x: inset, y: tunnelFacts[0].frame.maxY + 14))
        tunnelFacts[2].setFrameOrigin(NSPoint(x: inset + full - tunnelFacts[2].frame.width, y: tunnelFacts[1].frame.minY))
        tunnelFacts[0].update([[Self.rate(value.history.download), Self.rate(value.history.upload)],
                               [Self.bytes(row.map { Double($0.down) }), Self.bytes(row.map { Double($0.up) })],
                               [Self.rate(net.downloadBps), Self.rate(net.uploadBps)]])
        tunnelFacts[1].update([[value.detail], [row?.iface ?? ""], [row?.link ?? ""],
                               [row.map { $0.primary ? text("Phone", "휴대폰") : text("Another connection", "다른 연결") } ?? ""],
                               [row.map { $0.via == "mux" ? text("\($0.lanes) Wi-Fi links", "Wi-Fi 연결 \($0.lanes)개") :
                                       text("Separate streams", "개별 연결") } ?? ""]])
        tunnelFacts[2].update(([row?.tcp, row?.udp, row?.limit, row?.dns, row?.pending].map { $0.map(String.init) } + [row.map { String($0.busy) }])
            .map { [$0 ?? ""] })
        return tunnelFacts[2].frame.maxY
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

    // What VoiceOver reads for the places on the way out.
    var spokenHops: [String] { rows.filter { !$0.isHidden }.compactMap { $0.accessibilityValue() as? String } }
    var hasHistory: Bool { !strip.isHidden && !strip.samples.isEmpty }
    var buttons: [String] { [primary, disconnect].filter { !$0.isHidden }.map { $0.title } }

    var filled: [String] { [primary, disconnect, refresh, more].filter { !$0.isHidden && $0.keyEquivalent == "\r" }.map { $0.title } }
    var clipped: [String] { clippedText(in: view) }

    static func selfTest() {
        precondition([nil, .infinity, -1, 0].allSatisfy { rate($0) == "" }, "Neither a dash nor a zero")
        precondition(rate(999) == "999 B/s")
        precondition(rate(1000) == "1.0 KB/s" && rate(1_000_000) == "1.0 MB/s")
        precondition(Reading.reply(18).label == "18 ms" && Reading.reply(3021).label == "3.0 s" &&
                     Reading.waiting.label == ">3 s" && Reading.reply(12_000).label == "12 s")

        // The way out is on screen only while there is one. VoiceOver gets a
        // word for each place, also for a fine one that shows none.
        let phases: [Phase] = [.idle, .joining, .searching, .approval, .connecting, .tunnel, .disconnected, .error, .fatal, .stopping]
        for phase in phases {
            for state in [NetworkState.unknown, .online, .offline, .captive, .stopped, .needsLogin, .missing, .degraded] {
                var net = NetworkSnapshot()
                net.internet = state
                net.tailscale = state
                let value = StatusReadout(phase: phase, network: net), hops = value.hops()
                precondition(hops.count == (phase == .tunnel ? state == .missing ? 2 : 3 : 0), "Show the path while connected")
                for detail in [false, true] {
                    let panel = NetworkPanel(detail: detail)
                    panel.update(value)
                    precondition(panel.spokenHops == value.hops(detail: detail).map { $0.spoken } && hops.allSatisfy { !$0.word.isEmpty })
                    precondition(!readableText(in: panel.view).contains(where: isJoined) && panel.clipped.isEmpty, "\(panel.clipped)")
                }
                precondition(!isJoined(value.summary))
            }
        }

        // The problem decides where the path breaks and what the bar shows.
        var history = LinkHistory()
        history.record(LinkStats.parse(testStats)!, at: 0)
        var net = NetworkSnapshot()
        net.internet = .online
        net.tailscale = .online
        var value = StatusReadout(phase: .tunnel, network: net, history: history)
        precondition(value.bar == .number("13", "ms") && value.issue == nil && value.note.isEmpty)
        precondition(value.summary.contains(text("Phone 13 ms", "휴대폰 13 ms")), "The number has words: \(value.summary)")
        var device = value
        (device.peer.name, device.peer.selected, device.peer.latency) = ("nas", true, 18)
        precondition(device.bar == .number("18", "ms") && device.summary.contains("nas 18 ms") && device.summary.contains("13 ms"), device.summary)
        precondition(value.hops().map { $0.result.full } == ["", "", ""], "A fine place shows no word, and the large number shows once")
        value.network.tailscale = .offline
        precondition(value.hops().map { $0.state } == [.good, .good, .broken] && value.issue == .tailscaleDown)
        precondition(value.hops()[2].spoken == text("Tailscale Offline", "Tailscale 연결 끊김") && value.hops()[2].result.full.isEmpty,
                     "The title names the place, VoiceOver gets the word")
        value.network.internet = .offline
        precondition(value.hops().map { $0.result.full } == ["", "", text("Offline", "연결 끊김")], "The title names only the first one")
        value.network.internet = .online
        precondition(value.bar == .mark("exclamationmark.triangle.fill", StatusReadout.tailscaleSymbol))
        value.network.internet = .offline
        precondition(value.hops()[1].state == .broken && value.title == text("Internet is not replying", "인터넷 응답 없음"))
        // Turning Tailscale off is a choice. It is a break only while a device is watched.
        value.network = net
        value.network.tailscale = .stopped
        precondition(value.issue == nil && value.hops()[2].state == .unknown)
        value.peer.selected = true
        precondition(value.issue == .tailscaleDown && value.hops()[2].state == .broken)
        value.peer = PeerReadout()
        // An unchecked connection is not a broken one.
        value.network = NetworkSnapshot()
        precondition(value.issue == nil && value.hops()[1].state == .unknown)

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
        precondition(quiet.history.replies.last?.result == .loss && quiet.reading == .timeout, "Count a missed check")
        precondition(quiet.title == text("Slow", "느림") && quiet.note.isEmpty && quiet.bar == .mark("xmark", nil) && quiet.hops()[0].state == .attention)
        precondition(Set(quiet.summary.split(separator: "\n")).count == quiet.summary.split(separator: "\n").count, quiet.summary)
        quiet = phone([12500, 0, 0, 0])
        let connected = text("Connected", "연결됨")
        precondition(quiet.history.replies.filter { $0.result == .loss }.count == 3)
        precondition(quiet.issue == .phoneSilent && quiet.title != connected, "A silent phone must not look connected")
        precondition(quiet.hero == .none, "The title says it already")
        precondition(quiet.hops()[0].state == .broken && !quiet.reachesPhone && quiet.suggestsRetry)
        precondition(quiet.bar == .mark("exclamationmark.triangle.fill", StatusReadout.phoneSymbol))
        quiet.network.internet = .offline
        quiet.peer.selected = true
        quiet.peer.latency = 18
        precondition(quiet.issue == .phoneSilent && quiet.hops()[1].state == .unknown, "The first break decides")
        quiet.network.internet = .online
        precondition(quiet.hops()[1...].allSatisfy { $0.state == .unknown && $0.result.full.isEmpty },
                     "Results from before the break must not look current")
        quiet.network.internetChecks = [WebObservation(code: 204, elapsedMs: 63)]
        let window = NetworkPanel(detail: true)
        window.update(quiet)
        precondition(!window.labels.contains { $0.stringValue == "HTTP 204" })
        quiet.history = phone([12500]).history
        window.update(quiet)
        precondition(window.labels.contains { $0.stringValue == "HTTP 204" })
        precondition(phone([12500, 0, 0, 12500]).issue == nil, "A reply ends it")
        // Counters that expired, or never came, are not healthy. A new
        // connection has time for its first checks.
        for replies in [[], [12500], [12500, 0]] {
            let late = phone(replies, silence: LinkHistory.patience)
            precondition(late.issue == .noReport && late.title != connected && late.note.isEmpty &&
                         late.hops()[0].state == .waiting && late.hops()[1].state == .unknown,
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

        // Offer Retry for a break or a slow path, not where it cannot help.
        var broken = StatusReadout(phase: .tunnel, network: net, history: history)
        precondition(!broken.suggestsRetry)
        broken.network.tailscale = .offline
        precondition(broken.suggestsRetry)
        broken.network.internet = .offline
        precondition(broken.suggestsRetry)
        broken.network = net
        broken.peer.selected = true
        broken.peer.latency = 238
        precondition(broken.suggestsRetry && broken.title == text("Slow", "느림") && broken.note.isEmpty)
        for state in [NetworkState.stopped, .needsLogin] {
            broken.network.tailscale = state
            precondition(broken.issue == .tailscaleDown && !broken.suggestsRetry && !broken.note.isEmpty,
                         "Retry cannot turn Tailscale on or sign in")
        }
        // Without a connection a chosen device keeps its own row and time.
        broken = StatusReadout(phase: .idle, network: net, peer: broken.peer)
        broken.peer.name = "nas"
        precondition(broken.hops().map { $0.spoken } == [text("nas Slow 238 ms", "nas 느림 238 ms")])

        // What is wrong is the title and what helps is the sentence. A long
        // sentence stays whole.
        let problem = Problem("Could not set temporary DNS. Check VPN and DNS settings.")
        precondition(problem.title == "Could not set temporary DNS" && problem.help == "Check VPN and DNS settings.")
        let declined = Problem("The phone declined this Mac.")
        precondition(declined.title == "The phone declined this Mac" && declined.help.isEmpty)
        let long = "Update zRelay on the phone to approve this Mac securely."
        precondition(Problem(long).title == Problem("").title && Problem(long).help == long && Problem("").help.isEmpty)

        // Only an explicit reading changes the route advice.
        value.network = net
        precondition(StatusReadout(phase: .tunnel, network: net).issue == nil)
        var bypass = LinkHistory()
        bypass.record(LinkStats.parse(testStats.replacingOccurrences(of: "\"primary\":true", with: "\"primary\":false"))!, at: 0)
        value.history = bypass
        precondition(value.issue == .bypass && value.hops()[2].state == .attention)
        value.network.tailscale = .missing
        precondition(value.issue == nil)

        // One timeout is slow. Two in a row are a break. Neither is a time.
        let now = Date()
        value = StatusReadout(phase: .tunnel, network: net, history: history)
        value.peer.selected = true
        value.peer.fresh = true
        value.peer.history = [PeerSample(result: .loss, path: nil, at: now)]
        precondition(value.reading == .timeout && value.bar == .mark("xmark", nil) && value.title == text("Slow", "느림"),
                     "Nothing that timed out looks connected without a problem")
        value.peer.history.append(PeerSample(result: .loss, path: nil, at: now))
        precondition(value.issue == .deviceSilent && value.hops()[2].state == .broken)

        // A phone that answers fast and an Internet that does not: the mobile
        // network is slow. One fast reply in between does not change that.
        value.peer.history = [101, 250, 469, -1, 523, 208, 264, 266, 273, -1, 90].map {
            PeerSample(result: $0 < 0 ? .loss : .reply(latencyMs: $0, path: "ICMP"), path: nil, at: now)
        }
        value.peer.latency = 90
        precondition(value.issue == .deviceSlow && value.note.isEmpty)
        value.network.internetChecks = [WebObservation(code: 204, elapsedMs: 932), WebObservation(code: 204, elapsedMs: 632)]
        precondition(value.issue == .internetSlow && value.title == text("Slow", "느림") && !value.note.isEmpty && !value.suggestsRetry)
        precondition(value.hops().map { $0.state } == [.good, .attention, .good])
        value.network.internetChecks[1] = WebObservation(code: 204, elapsedMs: 140)
        precondition(value.issue == .deviceSlow && value.hops()[1].state == .good, "One slow site is not a slow network")
        value.peer.history = [18, 320, 21, 19, 17].map { PeerSample(result: .reply(latencyMs: $0, path: "ICMP"), path: nil, at: now) }
        precondition(value.issue == nil, "One late reply is over with the next one")

        // Only the chosen name gets shorter.
        let small = NSFont.systemFont(ofSize: 12)
        let name = Phrase("DERP ", name: "custom-region-in-the-basement-1").fitting(157, small)
        precondition(name.hasPrefix("DERP cust") && name.hasSuffix("…") && (name as NSString).size(withAttributes: [.font: small]).width <= 157)
        precondition(Phrase("DERP ", name: "sin").fitting(157, small) == "DERP sin" && Phrase("DERP ", name: "sin").fitting(1, small) == "DERP …")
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
        precondition(ApprovalRequest("Allow on your phone") == nil)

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
