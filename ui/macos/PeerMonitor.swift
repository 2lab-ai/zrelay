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

// Average and extrema cover replies only. A timeout counts as a loss and an
// unknown attempt stays outside the denominator.
struct ReplyStats {
    let average, fastest, slowest: Int?
    let replies, lost, unknown: Int

    init(_ samples: [PeerSample]) {
        let times = samples.compactMap { sample -> Int? in
            if case let .reply(ms, _) = sample.result { return ms }
            return nil
        }
        lost = samples.filter { $0.result == .loss }.count
        unknown = samples.filter { $0.result == .unknown }.count
        replies = times.count
        fastest = times.min()
        slowest = times.max()
        average = times.isEmpty ? nil :
            Int((Double(times.reduce(0, +)) / Double(times.count)).rounded())
    }

    var timing: String {
        guard let average = average, let fastest = fastest, let slowest = slowest else { return "–" }
        return "\(average) / \(fastest) / \(slowest) ms"
    }

    var loss: String {
        let measured = replies + lost
        let ratio = measured == 0 ? "–" : text("\(lost) of \(measured)", "\(measured)회 중 \(lost)회")
        return unknown == 0 ? ratio : ratio + text(" · \(unknown) unknown", " · 미확인 \(unknown)회")
    }
}

struct PeerSnapshot {
    let peer: String?
    let name: String?
    let path: String?
    let latencyMs: Int?
    let isStale: Bool
    let pendingSlow: Bool
    let history: [PeerSample]

    static let empty = PeerSnapshot(peer: nil, name: nil, path: nil, latencyMs: nil,
                                    isStale: true, pendingSlow: false, history: [])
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
            let result = Self.ping(peer, icmp: true, seconds: 12, cancellation)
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
            let probe = Self.ping(peer, icmp: false, seconds: 4, cancellation)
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

    private nonisolated static func ping(_ peer: PeerChoice, icmp: Bool, seconds: Int,
                                         _ cancel: CheckCancellation) -> PeerPingResult {
        guard let data = LocalStatus.ask(.ping(ip: peer.ip, icmp: icmp, seconds: seconds),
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
        let stale = latest.map { !(0..<Self.staleAfter).contains(now.timeIntervalSince($0.at)) } ?? false
        let waiting = pingStarted.map { now.timeIntervalSince($0) >= 3 } ?? false
        var latency: Int?
        if !stale, !waiting, case let .reply(ms, _)? = latest?.result { latency = ms }
        return PeerSnapshot(peer: selected.ip, name: selected.name, path: stale || waiting ? nil : latest?.path,
                            latencyMs: latency, isStale: !waiting && stale, pendingSlow: waiting, history: samples)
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
        DispatchQueue.global(qos: .utility).async {
            let data = LocalStatus.ask(.status(peers: true), timeout: 5, cancellation: cancellation)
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
    static func preview(_ rows: [PeerSample], at date: Date, waiting: Bool,
                        name: String = text("Office Mac", "사무실 Mac")) -> PeerSnapshot {
        let monitor = PeerMonitor()
        monitor.selected = PeerChoice(name: name, ip: "100.64.1.2")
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
        let now = Date()
        let silent = ReplyStats([PeerSample](repeating: PeerSample(result: .unknown, path: nil, at: now), count: 2))
        precondition(silent.average == nil && silent.loss == text("– · 2 unknown", "– · 미확인 2회"))

        // The same rolling history and snapshot used by the menu, without I/O.
        let monitor = PeerMonitor()
        monitor.selected = peers[0]
        for ms in [9999, 193, 8, 826] {
            monitor.record(PeerSample(result: .reply(latencyMs: ms, path: "ICMP"), path: "Direct", at: now))
        }
        monitor.record(PeerSample(result: .loss, path: nil, at: now))
        monitor.record(PeerSample(result: .unknown, path: nil, at: now))
        let sample = monitor.makeSnapshot(now: now)
        let stats = ReplyStats(sample.history)
        precondition(sample.history.count == 6 && stats.replies == 4)
        precondition(stats.average == 2757 && stats.fastest == 8 && stats.slowest == 9999)
        precondition(stats.loss == text("1 of 5 · 1 unknown", "5회 중 1회 · 미확인 1회"))
        precondition(sample.path == nil && sample.latencyMs == nil)
        for _ in 0..<5 { monitor.record(PeerSample(result: .unknown, path: nil, at: now)) }
        let full = monitor.makeSnapshot(now: now)
        precondition(full.history.count == 10 && ReplyStats(full.history).average == 342)
        monitor.pingStarted = now
        let waiting = monitor.makeSnapshot(now: now.addingTimeInterval(3))
        precondition(waiting.pendingSlow && waiting.latencyMs == nil)
        let pending = StatusReadout(phase: .tunnel, peer: PeerReadout(waiting), now: now.addingTimeInterval(3))
        precondition(pending.reading == .waiting && pending.note.contains(text("Waiting", "기다리고")))
        monitor.pingStarted = nil
        monitor.record(PeerSample(result: .reply(latencyMs: 3021, path: "ICMP"), path: "Direct", at: now))
        let fresh = monitor.makeSnapshot(now: now)
        precondition(fresh.latencyMs == 3021 && fresh.path == "Direct")
        let expired = monitor.makeSnapshot(now: now.addingTimeInterval(35))
        precondition(expired.isStale && expired.latencyMs == nil && expired.path == nil)
        precondition(StatusReadout(phase: .tunnel, peer: PeerReadout(expired), now: now).reading == .missing)
        monitor.clear()
        precondition(monitor.makeSnapshot(now: now).history.isEmpty)
    }
}
