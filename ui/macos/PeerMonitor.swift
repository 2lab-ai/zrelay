import AppKit
import Darwin

/// A peer shown by the read-only Tailscale peer picker.
struct PeerChoice: Equatable {
    let name: String
    let ip: String

    init?(name: String, ip: String) {
        let value = ip.trimmingCharacters(in: .whitespacesAndNewlines)
        guard PeerMonitor.isValidPeer(value) else { return nil }
        let cleanName = PeerMonitor.cleanLabel(name)
        self.name = cleanName.isEmpty ? value : cleanName
        self.ip = value
    }
}

enum PeerPingResult: Equatable {
    case reply(latencyMs: Int, path: String)
    case loss
    case unknown
}

struct PeerSample {
    let result: PeerPingResult
    let path: String?
    let at: Date
}

struct PeerSnapshot {
    let peer: String?
    let name: String?
    let barText: String
    let pathText: String
    let lastText: String
    let ageText: String
    let statsText: String
    let lossText: String
    let latencyMs: Int?
    let sampleCount: Int
    let replyCount: Int
    let isStale: Bool
    let pendingSlow: Bool
    let history: [PeerSample]

    static let empty = PeerSnapshot(peer: nil, name: nil, barText: "", pathText: "—",
                                    lastText: "—", ageText: "—", statsText: "—",
                                    lossText: "—", latencyMs: nil,
                                    sampleCount: 0, replyCount: 0, isStale: true, pendingSlow: false, history: [])
}

private struct TailnetStatus: Decodable {
    struct Peer: Decodable {
        let HostName: String?
        let DNSName: String?
        let TailscaleIPs: [String]?
    }

    let Peer: [String: Peer]?
}

@MainActor
final class PeerMonitor: NSObject {
    private static let sampleLimit = 10
    private static let sampleInterval: TimeInterval = 5
    private static let staleAfter: TimeInterval = 35

    var onChange: ((PeerSnapshot) -> Void)?
    private(set) var snapshot = PeerSnapshot.empty

    private var selected: PeerChoice?
    private var samples: [PeerSample] = []
    private var timer: Timer?
    private var token: CheckCancellation?
    private var generation = 0
    private var sleeping = false
    private var nextPing: TimeInterval = 0
    private var pingStarted: Date?

    private func start() {
        let center = NSWorkspace.shared.notificationCenter
        center.addObserver(self, selector: #selector(sleep), name: NSWorkspace.willSleepNotification, object: nil)
        center.addObserver(self, selector: #selector(wake), name: NSWorkspace.didWakeNotification, object: nil)
        let timer = Timer(timeInterval: 1, target: self, selector: #selector(tick), userInfo: nil, repeats: true)
        self.timer = timer
        RunLoop.main.add(timer, forMode: .common)
        refresh()
    }

    @objc private func sleep() {
        sleeping = true
        clear()
        publish()
    }

    @objc private func wake() {
        sleeping = false
        clear()
        refresh()
    }

    @objc private func tick() {
        guard !sleeping else { return }
        if token == nil && ProcessInfo.processInfo.systemUptime >= nextPing { refresh() }
        else { publish() }
    }

    private func clear() {
        token?.cancel()
        token = nil
        pingStarted = nil
        generation += 1
        samples.removeAll()
    }

    /// Stop probing and forget the session-only address and measurements.
    func stop() {
        timer?.invalidate()
        timer = nil
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        clear()
        sleeping = false
        selected = nil
        publish()
    }

    @discardableResult
    func select(_ choice: PeerChoice) -> Bool {
        guard Self.isValidPeer(choice.ip) else { return false }
        clear()
        selected = choice
        if timer == nil { start() } else { refresh() }
        return true
    }

    @discardableResult
    func select(_ ip: String) -> Bool {
        guard let choice = PeerChoice(name: ip, ip: ip) else { return false }
        return select(choice)
    }

    func networkChanged() {
        guard !sleeping, selected != nil else { return }
        clear()
        refresh()
    }

    func refresh() {
        guard !sleeping, let peer = selected, token == nil else { return }
        let epoch = generation
        let cancellation = CheckCancellation()
        token = cancellation
        pingStarted = Date()
        nextPing = ProcessInfo.processInfo.systemUptime + Self.sampleInterval
        publish()
        DispatchQueue.global(qos: .utility).async { [weak self] in
            let result = Self.ping(peer, flag: "--icmp", seconds: 12, cancellation)
            let at = Date()
            guard !cancellation.isCancelled else { return }
            let measurement: PeerPingResult
            switch result {
            case .reply(_, "ICMP"), .loss: measurement = result
            default: measurement = .unknown
            }
            // Show the measured ICMP result immediately. A slower path check
            // must not delay it or appear as a slow ICMP request.
            DispatchQueue.main.async { [weak self] in
                guard let self = self, self.generation == epoch, self.token === cancellation else { return }
                self.pingStarted = nil
                self.record(PeerSample(result: measurement, path: nil, at: at))
                if case .reply = measurement {} else { self.token = nil }
                self.publish()
            }
            guard case .reply = measurement else { return }
            let probe = Self.ping(peer, flag: "--until-direct=false", seconds: 4, cancellation)
            let route: String?
            if case let .reply(_, path) = probe, path != "ICMP" { route = path } else { route = nil }
            DispatchQueue.main.async { [weak self] in
                guard let self = self, self.generation == epoch, self.token === cancellation,
                      self.samples.last?.at == at else { return }
                self.token = nil
                self.samples[self.samples.count - 1] = PeerSample(result: measurement, path: route, at: at)
                self.publish()
            }
        }
    }

    private nonisolated static func ping(_ peer: PeerChoice, flag: String, seconds: Int,
                                         _ cancel: CheckCancellation) -> PeerPingResult {
        guard let cli = LocalStatus.executable,
              let data = LocalStatus.run(cli, ["ping", flag, "--c=1", "--timeout=\(seconds)s", peer.ip],
                                         timeout: seconds + 2, allowFailure: true, cancellation: cancel)
        else { return .unknown }
        return parsePingOutput(String(decoding: data, as: UTF8.self), expected: peer.ip)
    }

    private func record(_ sample: PeerSample) {
        samples.append(sample)
        if samples.count > Self.sampleLimit { samples.removeFirst() }
    }

    private func publish() {
        snapshot = makeSnapshot(now: Date())
        onChange?(snapshot)
    }

    private func makeSnapshot(now: Date) -> PeerSnapshot {
        guard let selected = selected else { return .empty }
        let latest = samples.last
        let replies = samples.compactMap { sample -> Int? in
            if case let .reply(ms, _) = sample.result { return ms }
            return nil
        }
        let unknown = samples.filter {
            if case .unknown = $0.result { return true }
            return false
        }.count
        let loss = samples.filter {
            if case .loss = $0.result { return true }
            return false
        }.count
        let stale = latest.map { !(0..<Self.staleAfter).contains(now.timeIntervalSince($0.at)) } ?? false
        let age = latest.map { max(0, Int(now.timeIntervalSince($0.at))) }
        let waiting = pingStarted.map { now.timeIntervalSince($0) >= 3 } ?? false
        let path = stale || waiting ? "—" : latest?.path ?? "—"
        let last: String
        let bar: String
        var latency: Int?
        switch latest?.result {
        case let .reply(ms, _):
            latency = stale ? nil : ms
            last = stale ? "—" : "\(ms) ms"
            bar = stale ? "—" : (ms > 3_000 ? ">3 s" : "\(ms) ms")
        case .loss?:
            last = text("Timed out", "시간 초과")
            bar = stale ? "—" : text("Timeout", "시간 초과")
        case .unknown?:
            last = text("Unknown", "미확인")
            bar = "—"
        case nil:
            last = text("Checking…", "확인 중…")
            bar = "—"
        }
        let stats: String
        if replies.isEmpty {
            stats = waiting ? text("Measuring…", "측정 중…") : text("No measured replies", "측정된 응답 없음")
        } else {
            let minValue = replies.min()!
            let maxValue = replies.max()!
            let average = Int((Double(replies.reduce(0, +)) / Double(replies.count)).rounded())
            stats = text("Avg \(average) ms · Min \(minValue) ms · Max \(maxValue) ms",
                         "평균 \(average) ms · 최소 \(minValue) ms · 최대 \(maxValue) ms")
        }
        let measured = replies.count + loss
        let lossLabel: String
        if measured == 0 {
            lossLabel = unknown == 0 ? "—" : text("— · Unknown \(unknown)", "— · 미확인 \(unknown)")
        } else {
            lossLabel = text("Loss \(loss)/\(measured) · Unknown \(unknown)",
                             "손실 \(loss)/\(measured) · 미확인 \(unknown)")
        }
        return PeerSnapshot(peer: selected.ip, name: selected.name, barText: waiting ? ">3 s…" : bar,
                            pathText: path, lastText: waiting ? text(">3 s wait", "3초 넘게 대기") : last,
                            ageText: age.map { text("\($0)s ago", "\($0)초 전") } ?? "—", statsText: stats,
                            lossText: lossLabel,
                            latencyMs: waiting ? nil : latency,
                            sampleCount: samples.count, replyCount: replies.count, isStale: !waiting && stale,
                            pendingSlow: waiting, history: samples)
    }

    nonisolated static func isValidPeer(_ value: String) -> Bool {
        let parts = value.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4, parts[0] == "100", let subnet = UInt8(parts[1]),
              (64...127).contains(subnet) else { return false }
        return parts.allSatisfy { part in
            guard let byte = UInt8(part) else { return false }
            return String(byte) == part
        }
    }

    nonisolated static func cleanLabel(_ value: String) -> String {
        let scalars = value.unicodeScalars.filter { !CharacterSet.controlCharacters.contains($0) }
        return String(String.UnicodeScalarView(scalars)).trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "."))
            .prefix(80).description
    }

    nonisolated static func parsePeerChoices(_ data: Data) -> [PeerChoice] {
        guard let status = try? JSONDecoder().decode(TailnetStatus.self, from: data),
              let peers = status.Peer else { return [] }
        var result: [PeerChoice] = []
        var seen = Set<String>()
        for peer in peers.values {
            guard let ip = peer.TailscaleIPs?.first(where: { isValidPeer($0) }),
                  !seen.contains(ip) else { continue }
            let dns = peer.DNSName?.split(separator: ".").first.map(String.init)
            let label = dns ?? peer.HostName ?? ip
            guard let choice = PeerChoice(name: label, ip: ip) else { continue }
            seen.insert(ip)
            result.append(choice)
        }
        return result.sorted {
            $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending
        }
    }

    static func loadPeers(cancellation: CheckCancellation? = nil, _ completion: @escaping ([PeerChoice]) -> Void) {
        guard let executable = LocalStatus.executable else {
            DispatchQueue.main.async { completion([]) }
            return
        }
        DispatchQueue.global(qos: .utility).async {
            let data = LocalStatus.run(executable, ["status", "--json", "--peers=true"],
                                       timeout: 5, cancellation: cancellation)
            let peers = data.map(Self.parsePeerChoices) ?? []
            DispatchQueue.main.async { completion(peers) }
        }
    }

    // Parse one result for the selected numeric address. Never send raw CLI
    // output (including hostnames or direct endpoints) to the UI or logs.
    nonisolated static func parsePingOutput(_ output: String, expected: String? = nil) -> PeerPingResult {
        let lines = output.split(whereSeparator: \.isNewline)
        guard lines.count == 1, let line = lines.first, line.utf8.count < 1024 else { return .unknown }
        let prefix = "ping \"", suffix = "\" timed out"
        if line.hasPrefix(prefix), line.hasSuffix(suffix) {
            let ip = String(line.dropFirst(prefix.count).dropLast(suffix.count))
            return isValidPeer(ip) && (expected == nil || ip == expected) ? .loss : .unknown
        }
        guard line.hasPrefix("pong from "), let via = line.range(of: " via ", options: .backwards),
              let time = line.range(of: " in ", options: .backwards), via.upperBound < time.lowerBound else {
            return .unknown
        }
        let source = line[..<via.lowerBound].dropFirst("pong from ".count)
        if let ip = expected, source != ip && !source.hasSuffix(" (\(ip))") { return .unknown }
        let raw = String(line[via.upperBound..<time.lowerBound])
        let duration = line[time.upperBound...]
        let ms = duration.hasSuffix("ms")
        let number = duration.dropLast(ms ? 2 : 1)
        guard duration.hasSuffix("s"), !number.isEmpty,
              number.utf8.allSatisfy({ (48...57).contains($0) || $0 == 46 }),
              let value = Double(number), value.isFinite, value >= 0, value <= (ms ? 12000 : 12),
              let path = normalizePath(raw) else { return .unknown }
        return .reply(latencyMs: Int((value * (ms ? 1 : 1000)).rounded()), path: path)
    }

    private nonisolated static func normalizePath(_ path: String) -> String? {
        if path == "ICMP" { return path }
        if path == "direct" { return "Direct" }
        if path.hasPrefix("DERP("), path.hasSuffix(")") {
            let region = path.dropFirst(5).dropLast()
            guard (1...32).contains(region.count),
                  region.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-") }) else { return nil }
            return "DERP (\(region))"
        }
        guard let split = path.lastIndex(of: ":"), let port = UInt16(path[path.index(after: split)...]),
              port > 0 else { return nil }
        let host = path[..<split]
        if host.hasPrefix("["), host.hasSuffix("]") {
            var address = in6_addr()
            guard inet_pton(AF_INET6, String(host.dropFirst().dropLast()), &address) == 1 else { return nil }
        } else {
            var address = in_addr()
            guard inet_pton(AF_INET, String(host), &address) == 1 else { return nil }
        }
        return "Direct"
    }

    #if NETWORK_FIXTURES
    static func preview(_ rows: [PeerSample], at date: Date, waiting: Bool) -> PeerSnapshot {
        let monitor = PeerMonitor()
        monitor.selected = PeerChoice(name: text("Office Mac", "사무실 Mac"), ip: "100.64.1.2")
        rows.forEach(monitor.record)
        if waiting { monitor.pingStarted = date.addingTimeInterval(-4) }
        return monitor.makeSnapshot(now: date)
    }
    #endif

    static func selfTest() {
        precondition(!isValidPeer("100.63.255.255"))
        precondition(isValidPeer("100.64.0.0"))
        precondition(isValidPeer("100.127.255.255"))
        precondition(!isValidPeer("100.128.0.1"))
        precondition(!isValidPeer("100.64.1"))
        precondition(!isValidPeer("100.64.1.1.example"))

        precondition(parsePingOutput("pong from peer (100.64.1.2) via DERP(sin) in 193ms") ==
                     .reply(latencyMs: 193, path: "DERP (sin)"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via direct in 8.4ms") ==
                     .reply(latencyMs: 8, path: "Direct"))
        precondition(parsePingOutput("ping \"100.64.1.2\" timed out") == .loss)
        precondition(parsePingOutput("pong from peer via DERP(sin) in 1ms\nextra") == .unknown)
        precondition(parsePingOutput("pong from peer via mystery in 1ms") == .unknown)

        let fixture = Data(#"{"Peer":{"a":{"HostName":"office","DNSName":"office.tail.test.","TailscaleIPs":["192.0.2.1","100.64.1.2"]},"b":{"HostName":"outside","TailscaleIPs":["10.0.0.2"]}}}"#.utf8)
        let peers = parsePeerChoices(fixture)
        precondition(peers.count == 1 && peers[0].name == "office" && peers[0].ip == "100.64.1.2")

        precondition(!isValidPeer("100.064.0.1") && !isValidPeer("100.64.0.1\n--help"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via ICMP in 213ms\n", expected: "100.64.1.2") ==
                     .reply(latencyMs: 213, path: "ICMP"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via ICMP in 3.021s") ==
                     .reply(latencyMs: 3021, path: "ICMP"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via 192.0.2.8:1234 in 3s") ==
                     .reply(latencyMs: 3000, path: "Direct"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via [2001:db8::8]:1234 in 3ms") ==
                     .reply(latencyMs: 3, path: "Direct"))
        precondition(parsePingOutput("pong from peer (100.64.1.2) via ICMP in 213ms", expected: "100.64.1.3") == .unknown)
        precondition(parsePingOutput("daemon timed out") == .unknown)
        precondition(parsePingOutput("ping \"100.64.1.2\" timed out", expected: "100.64.1.3") == .unknown)

        // Unknown samples have no measured denominator and must stay explicit.
        let unknownOnly = PeerMonitor()
        unknownOnly.selected = peers[0]
        let unknownTime = Date()
        unknownOnly.record(PeerSample(result: .unknown, path: nil, at: unknownTime))
        unknownOnly.record(PeerSample(result: .unknown, path: nil, at: unknownTime))
        let unknownSnapshot = unknownOnly.makeSnapshot(now: unknownTime)
        precondition(unknownSnapshot.lossText == text("— · Unknown 2", "— · 미확인 2"))

        // The same rolling history and snapshot used by the menu, without I/O.
        let now = Date()
        let monitor = PeerMonitor()
        monitor.selected = peers[0]
        for ms in [9999, 193, 8, 826] {
            monitor.record(PeerSample(result: .reply(latencyMs: ms, path: "ICMP"), path: "Direct", at: now))
        }
        monitor.record(PeerSample(result: .loss, path: nil, at: now))
        monitor.record(PeerSample(result: .unknown, path: nil, at: now))
        let sample = monitor.makeSnapshot(now: now)
        precondition(sample.sampleCount == 6 && sample.replyCount == 4)
        precondition(sample.statsText.contains("2757 ms") && sample.statsText.contains("8 ms") &&
                     sample.statsText.contains("9999 ms"))
        precondition(sample.lossText.contains("1/5") && sample.pathText == "—" && sample.latencyMs == nil)
        for _ in 0..<5 { monitor.record(PeerSample(result: .unknown, path: nil, at: now)) }
        let full = monitor.makeSnapshot(now: now)
        precondition(full.history.count == 10 && full.statsText.contains("342 ms") &&
                     !full.statsText.contains("9999 ms"))
        monitor.pingStarted = now
        let waiting = monitor.makeSnapshot(now: now.addingTimeInterval(3))
        precondition(waiting.pendingSlow && waiting.barText == ">3 s…" && waiting.latencyMs == nil)
        let pending = StatusReadout(phase: .idle, subtitle: "", duration: nil, network: NetworkSnapshot(),
                                    history: LinkHistory(), peer: PeerReadout(waiting), automatic: false)
        precondition(pending.warning.isEmpty && pending.advice.contains(text("Waiting", "기다리고")))
        monitor.pingStarted = nil
        monitor.record(PeerSample(result: .reply(latencyMs: 3021, path: "ICMP"), path: "Direct", at: now))
        let fresh = monitor.makeSnapshot(now: now)
        precondition(fresh.latencyMs == 3021 && fresh.barText == ">3 s" && fresh.pathText == "Direct")
        let expired = monitor.makeSnapshot(now: now.addingTimeInterval(35))
        precondition(expired.isStale && expired.latencyMs == nil && expired.pathText == "—" && expired.barText == "—")
        monitor.clear()
        precondition(monitor.makeSnapshot(now: now).sampleCount == 0)
    }
}
