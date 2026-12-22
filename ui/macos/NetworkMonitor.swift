import AppKit
import Darwin
import Network

// These states are deliberately descriptive. Unknown means that no fresh,
// trustworthy observation is available, and is never treated as healthy.
enum NetworkState: Equatable {
    case unknown, online, offline, captive, stopped, needsLogin, missing, degraded
}

struct NetworkSnapshot {
    var internet: NetworkState = .unknown
    var tailscale: NetworkState = .unknown
    var internetChecks: [WebObservation] = []
    var downloadBps: Double?
    var uploadBps: Double?
    var interface: String?
    var lastInternet: Date?
    var lastTailscale: Date?
    var checking = false
    var checkingInternet = false

    mutating func expire(at now: Date) {
        if let date = lastInternet, !(0..<45).contains(now.timeIntervalSince(date)) {
            internet = .unknown
            internetChecks = []
            lastInternet = nil
        }
        if let date = lastTailscale, !(0..<25).contains(now.timeIntervalSince(date)) {
            tailscale = .unknown
            lastTailscale = nil
        }
    }
}

final class CheckCancellation: @unchecked Sendable {
    private let lock = NSLock()
    private var value = false

    var isCancelled: Bool {
        lock.lock()
        defer { lock.unlock() }
        return value
    }

    func cancel() {
        lock.lock()
        value = true
        lock.unlock()
    }
}

struct WebObservation {
    let code: Int
    let elapsedMs: Int
}

// Two small HTTPS probes are used only to establish reachability. Redirects
// are rejected and response bodies are cancelled before any bytes are read.
private final class WebCheck: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    private static let endpoints = [
        "https://www.gstatic.com/generate_204",
        "https://cp.cloudflare.com/generate_204"
    ]
    private let completion: (NetworkState, [WebObservation]) -> Void
    private var codes: [Int: Int] = [:]
    private var identifiers: [Int] = []
    private var started: TimeInterval = 0
    private var durations: [Int: Int] = [:]
    private var finished = 0
    private var completed = false

    init(completion: @escaping (NetworkState, [WebObservation]) -> Void) {
        self.completion = completion
    }

    static func classify(_ codes: [Int]) -> NetworkState {
        guard codes.count == endpoints.count else { return .unknown }
        if codes.allSatisfy({ $0 == 204 }) { return .online }
        if codes.contains(204) { return .degraded }
        if codes.contains(where: { $0 == 200 || (300..<400).contains($0) || $0 == 511 }) {
            return .captive
        }
        return codes.allSatisfy({ $0 == 0 }) ? .offline : .degraded
    }

    func start() -> URLSession {
        let config = URLSessionConfiguration.ephemeral
        config.httpCookieStorage = nil
        config.httpShouldSetCookies = false
        config.urlCredentialStorage = nil
        config.urlCache = nil
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        config.waitsForConnectivity = false
        config.timeoutIntervalForRequest = 4
        config.timeoutIntervalForResource = 5
        let session = URLSession(configuration: config, delegate: self, delegateQueue: nil)
        let tasks = Self.endpoints.map { endpoint -> URLSessionDataTask in
            var request = URLRequest(url: URL(string: endpoint)!)
            request.httpMethod = "HEAD"
            request.setValue("no-cache, no-store", forHTTPHeaderField: "Cache-Control")
            return session.dataTask(with: request)
        }
        // Freeze the endpoint order before the delegate queue sees a response.
        identifiers = tasks.map { $0.taskIdentifier }
        started = ProcessInfo.processInfo.systemUptime
        tasks.forEach { $0.resume() }
        return session
    }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        codes[task.taskIdentifier] = response.statusCode
        completionHandler(nil)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask,
                    didReceive response: URLResponse,
                    completionHandler: @escaping (URLSession.ResponseDisposition) -> Void) {
        codes[dataTask.taskIdentifier] = (response as? HTTPURLResponse)?.statusCode ?? 0
        completionHandler(.cancel)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    didCompleteWithError error: Error?) {
        if codes[task.taskIdentifier] == nil { codes[task.taskIdentifier] = 0 }
        durations[task.taskIdentifier] = Int(((ProcessInfo.processInfo.systemUptime - started) * 1000).rounded())
        finished += 1
        guard finished == Self.endpoints.count, !completed else { return }
        completed = true
        let ordered = identifiers.map { WebObservation(code: codes[$0] ?? 0, elapsedMs: durations[$0] ?? 0) }
        completion(Self.classify(ordered.map { $0.code }), ordered)
        session.finishTasksAndInvalidate()
    }
}

struct LocalStatus: Decodable {
    struct Node: Decodable { let Online: Bool? }
    let BackendState: String
    let TailscaleIPs: [String]?
    let Health: [String]?
    let node: Node?
    enum CodingKeys: String, CodingKey { case BackendState, TailscaleIPs, Health, node = "Self" }

    static func classify(_ data: Data) -> NetworkState {
        guard let status = try? JSONDecoder().decode(LocalStatus.self, from: data) else { return .unknown }
        switch status.BackendState {
        case "NeedsLogin", "NeedsMachineAuth": return .needsLogin
        case "Stopped": return .stopped
        case "Running":
            guard let online = status.node?.Online else { return .unknown }
            guard online else { return .offline }
            guard status.TailscaleIPs?.isEmpty == false else { return .unknown }
            return status.Health?.isEmpty == false ? .degraded : .online
        default: return .unknown
        }
    }

    // The background health check only reads local status. Peer probes run
    // separately after an explicit selection.
    static var executable: String? {
        let paths = [
            "/opt/homebrew/opt/tailscale/bin/tailscale",
            "/opt/homebrew/bin/tailscale",
            "/usr/local/opt/tailscale/bin/tailscale"
        ]
        return paths.first(where: { FileManager.default.isExecutableFile(atPath: $0) })
    }

    static func read(_ cancellation: CheckCancellation?) -> NetworkState {
        guard executable != nil else { return .missing }
        guard let data = ask(.status(peers: false), cancellation: cancellation) else { return .unknown }
        return classify(data)
    }

    // The daemon belongs to the user. Every call the app makes to it is listed
    // here and only reads: sign-in, routes and on/off state stay untouched.
    enum Question {
        case status(peers: Bool)
        case ping(ip: String, icmp: Bool, seconds: Int)

        var arguments: [String] {
            switch self {
            case let .status(peers): return ["status", "--json", "--peers=\(peers)"]
            case let .ping(ip, icmp, seconds):
                return ["ping", icmp ? "--icmp" : "--until-direct=false", "--c=1", "--timeout=\(seconds)s", ip]
            }
        }
    }

    static func ask(_ question: Question, timeout: Int = 3, allowFailure: Bool = false,
                    cancellation: CheckCancellation? = nil) -> Data? {
        guard let path = executable else { return nil }
        return run(path, question.arguments, timeout: timeout, allowFailure: allowFailure, cancellation: cancellation)
    }

    private static func terminate(_ command: Process, _ finished: DispatchSemaphore) {
        guard command.isRunning else { return }
        command.terminate()
        if finished.wait(timeout: .now() + .milliseconds(200)) == .timedOut,
           command.isRunning {
            _ = Darwin.kill(command.processIdentifier, SIGKILL)
            _ = finished.wait(timeout: .now() + .milliseconds(200))
        }
    }

    fileprivate static func run(_ path: String, _ arguments: [String], timeout: Int = 3,
                                allowFailure: Bool = false, cancellation: CheckCancellation? = nil) -> Data? {
        guard let result = capture(path, arguments, timeout: timeout, cancellation: cancellation),
              allowFailure || result.success else { return nil }
        return result.data
    }

    static func capture(_ path: String, _ arguments: [String], timeout: Int,
                        cancellation: CheckCancellation?) -> (data: Data, success: Bool)? {
        guard cancellation?.isCancelled != true else { return nil }
        let command = Process()
        command.executableURL = URL(fileURLWithPath: path)
        command.arguments = arguments
        command.environment = ProcessInfo.processInfo.environment.merging(["TAILSCALE_BE_CLI": "1"]) { _, new in new }
        let pipe = Pipe()
        command.standardInput = FileHandle.nullDevice
        command.standardError = FileHandle.nullDevice
        command.standardOutput = pipe
        let finished = DispatchSemaphore(value: 0)
        command.terminationHandler = { _ in finished.signal() }
        defer { try? pipe.fileHandleForReading.close() }
        do { try command.run() } catch {
            try? pipe.fileHandleForWriting.close()
            return nil
        }

        let deadline = DispatchTime.now() + .seconds(timeout)
        guard let data = output(pipe.fileHandleForReading, until: deadline, cancellation: cancellation),
              cancellation?.isCancelled != true else {
            terminate(command, finished)
            return nil
        }
        // A child can close stdout and then hang. Keep cancellation responsive
        // while waiting for actual termination, even after the pipe reached EOF.
        while finished.wait(timeout: min(deadline, .now() + .milliseconds(100))) == .timedOut {
            if .now() >= deadline || cancellation?.isCancelled == true {
                terminate(command, finished)
                return nil
            }
        }
        guard cancellation?.isCancelled != true, command.terminationReason == .exit else { return nil }
        return (data, command.terminationStatus == 0)
    }

    static func output(_ file: FileHandle, until deadline: DispatchTime,
                       cancellation: CheckCancellation? = nil) -> Data? {
        var event = pollfd(fd: file.fileDescriptor, events: Int16(POLLIN), revents: 0)
        var buffer = [UInt8](repeating: 0, count: 16_384)
        var data = Data()
        while data.count <= 4 * 1024 * 1024 {
            if cancellation?.isCancelled == true { return nil }
            let now = DispatchTime.now().uptimeNanoseconds
            guard now < deadline.uptimeNanoseconds else { return nil }
            let remaining = Int32((deadline.uptimeNanoseconds - now) / 1_000_000)
            let polled = Darwin.poll(&event, 1, min(remaining, 100))
            if polled == 0 { continue }
            guard polled > 0 else { return nil }
            let count = Darwin.read(event.fd, &buffer, buffer.count)
            if count == 0 { return data }
            guard count > 0 else { return nil }
            data.append(contentsOf: buffer.prefix(count))
        }
        return nil
    }
}

// Counters are read from the physical Wi-Fi/Ethernet interfaces. The utun
// relay interface is excluded so relayed traffic is not counted twice.
private struct InterfaceSample {
    struct Bytes {
        let received: UInt64
        let sent: UInt64
    }
    let time: TimeInterval
    var counters: [String: Bytes] = [:]

    mutating func add(_ name: String, _ received: UInt64, _ sent: UInt64) {
        guard name.hasPrefix("en"), !name.dropFirst(2).isEmpty,
              name.dropFirst(2).allSatisfy({ $0.isNumber }) else { return }
        counters[name] = Bytes(received: received, sent: sent)
    }

    func update(_ state: inout NetworkSnapshot, since previous: InterfaceSample?) {
        state.downloadBps = nil
        state.uploadBps = nil
        state.interface = counters.isEmpty ? nil : counters.keys.sorted().joined(separator: ", ")
        guard let previous = previous, !counters.isEmpty, counters.keys == previous.counters.keys else { return }
        let elapsed = time - previous.time
        guard elapsed > 0, elapsed < 4 else { return }
        var received = 0.0
        var sent = 0.0
        for (name, bytes) in counters {
            guard let before = previous.counters[name], bytes.received >= before.received,
                  bytes.sent >= before.sent else { return }
            received += Double(bytes.received - before.received)
            sent += Double(bytes.sent - before.sent)
        }
        state.downloadBps = received / elapsed
        state.uploadBps = sent / elapsed
    }

    static func read() -> InterfaceSample {
        var sample = InterfaceSample(time: ProcessInfo.processInfo.systemUptime)
        var mib: [Int32] = [CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0]
        var size = 0
        guard sysctl(&mib, 6, nil, &size, nil, 0) == 0, size > 0 else { return sample }
        let buffer = UnsafeMutableRawPointer.allocate(byteCount: size, alignment: MemoryLayout<if_msghdr2>.alignment)
        defer { buffer.deallocate() }
        guard sysctl(&mib, 6, buffer, &size, nil, 0) == 0 else { return sample }
        var offset = 0
        while offset + 4 <= size {
            let ptr = buffer.advanced(by: offset)
            var length: UInt16 = 0
            memcpy(&length, ptr, 2)
            guard length >= 4, Int(length) <= size - offset else { break }
            offset += Int(length)
            guard ptr.load(fromByteOffset: 3, as: UInt8.self) == UInt8(RTM_IFINFO2),
                  Int(length) >= MemoryLayout<if_msghdr2>.size else { continue }
            var message = if_msghdr2()
            memcpy(&message, ptr, MemoryLayout<if_msghdr2>.size)
            guard message.ifm_flags & IFF_UP != 0, message.ifm_flags & IFF_RUNNING != 0 else { continue }
            var name = [CChar](repeating: 0, count: Int(IFNAMSIZ))
            guard if_indextoname(UInt32(message.ifm_index), &name) != nil else { continue }
            sample.add(String(cString: name), message.ifm_data.ifi_ibytes, message.ifm_data.ifi_obytes)
        }
        return sample
    }
}

@MainActor
final class NetworkMonitor: NSObject {
    var onUpdate: ((NetworkSnapshot) -> Void)?
    var onReset: ((_ sleeping: Bool) -> Void)?
    private var snapshot = NetworkSnapshot()
    private var timer: Timer?
    private var path: NWPathMonitor?
    private var sleeping = false
    private var generation = 0
    private var sampling = false
    private var previous: InterfaceSample?
    private var statusToken: CheckCancellation?
    private var nextStatus: TimeInterval = 0
    private var nextWeb: TimeInterval = 0
    private var web: URLSession?
    private var webID = 0
    private var automatic = false

    func start(automatic: Bool = false) {
        guard timer == nil else { return }
        self.automatic = automatic
        sleeping = false
        let center = NSWorkspace.shared.notificationCenter
        center.addObserver(self, selector: #selector(sleep(_:)), name: NSWorkspace.willSleepNotification, object: nil)
        center.addObserver(self, selector: #selector(wake(_:)), name: NSWorkspace.didWakeNotification, object: nil)
        let monitor = NWPathMonitor()
        path = monitor
        monitor.pathUpdateHandler = { [weak self, weak monitor] _ in
            DispatchQueue.main.async {
                guard let self = self, let monitor = monitor, self.path === monitor else { return }
                self.networkChanged()
            }
        }
        monitor.start(queue: .main)
        let timer = Timer(timeInterval: 1, target: self, selector: #selector(tick(_:)), userInfo: nil, repeats: true)
        timer.tolerance = 0.15
        self.timer = timer
        RunLoop.main.add(timer, forMode: .common)
        check(manual: false)
    }

    func stop() {
        timer?.invalidate()
        timer = nil
        path?.cancel()
        path = nil
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        clear()
    }

    func refresh() { check(manual: true) }

    func setAutomatic(_ enabled: Bool) {
        automatic = enabled
        nextWeb = 0
        if !enabled { cancelWeb() }
        check(manual: false)
    }

    func networkChanged() {
        guard timer != nil, !sleeping else { return }
        clear()
        onReset?(false)
        publish()
    }

    @objc private func sleep(_ notification: Notification) {
        sleeping = true
        clear()
        onReset?(true)
        publish()
    }

    @objc private func wake(_ notification: Notification) {
        sleeping = false
        networkChanged()
    }

    private func clear() {
        generation += 1
        previous = nil
        snapshot = NetworkSnapshot()
        nextStatus = 0
        nextWeb = 0
        statusToken?.cancel()
        statusToken = nil
        cancelWeb()
    }

    private func cancelWeb() {
        webID += 1
        web?.invalidateAndCancel()
        web = nil
    }

    private func publish() {
        guard timer != nil else { return }
        snapshot.expire(at: Date())
        snapshot.checkingInternet = !sleeping && web != nil
        snapshot.checking = !sleeping && (web != nil || statusToken != nil)
        onUpdate?(snapshot)
    }

    @objc private func tick(_ timer: Timer) {
        guard !sleeping else { return }
        check(manual: false)
        guard !sampling else { return }
        sampling = true
        let epoch = generation
        DispatchQueue.global(qos: .utility).async { [weak self] in
            let sample = InterfaceSample.read()
            DispatchQueue.main.async {
                guard let self = self else { return }
                self.sampling = false
                guard self.generation == epoch else { return }
                sample.update(&self.snapshot, since: self.previous)
                self.previous = sample
                self.publish()
            }
        }
    }

    private func check(manual: Bool) {
        guard timer != nil, !sleeping else { return }
        let now = ProcessInfo.processInfo.systemUptime
        if statusToken == nil && (manual || now >= nextStatus) {
            nextStatus = now + 15
            let token = CheckCancellation()
            statusToken = token
            let epoch = generation
            DispatchQueue.global(qos: .utility).async { [weak self] in
                let result = LocalStatus.read(token)
                DispatchQueue.main.async {
                    guard let self = self, self.statusToken === token else { return }
                    self.statusToken = nil
                    guard self.generation == epoch, !token.isCancelled else { return }
                    self.snapshot.tailscale = result
                    self.snapshot.lastTailscale = Date()
                    self.publish()
                }
            }
        }
        if web == nil && (manual || (automatic && now >= nextWeb)) {
            nextWeb = now + 30
            webID += 1
            let id = webID
            web = WebCheck { [weak self] result, observations in
                DispatchQueue.main.async {
                    guard let self = self, self.webID == id else { return }
                    self.web = nil
                    self.snapshot.internet = result
                    self.snapshot.internetChecks = observations
                    self.snapshot.lastInternet = Date()
                    self.publish()
                }
            }.start()
        }
        if manual || snapshot.checking != (web != nil || statusToken != nil) { publish() }
    }

    static func selfTest() {
        precondition(WebCheck.classify([204, 204]) == .online)
        precondition(WebCheck.classify([204, 0]) == .degraded)
        precondition(WebCheck.classify([0, 0]) == .offline)
        precondition(WebCheck.classify([200, 302]) == .captive)
        precondition(WebCheck.classify([503, 0]) == .degraded)
        precondition(WebCheck.classify([]) == .unknown)

        func local(_ json: String) -> NetworkState { LocalStatus.classify(Data(json.utf8)) }
        precondition(local(#"{"BackendState":"NeedsLogin"}"#) == .needsLogin)
        precondition(local(#"{"BackendState":"NeedsMachineAuth"}"#) == .needsLogin)
        precondition(local(#"{"BackendState":"Stopped"}"#) == .stopped)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":false}}"#) == .offline)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":true},"TailscaleIPs":["100.64.0.1"]}"#) == .online)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":true},"TailscaleIPs":["100.64.0.1"],"Health":["warning"]}"#) == .degraded)
        precondition(local("{") == .unknown)
        precondition(LocalStatus.Question.status(peers: true).arguments == ["status", "--json", "--peers=true"])
        precondition(LocalStatus.Question.ping(ip: "100.64.1.2", icmp: true, seconds: 12).arguments ==
                     ["ping", "--icmp", "--c=1", "--timeout=12s", "100.64.1.2"])

        let stalled = Pipe()
        precondition(LocalStatus.output(stalled.fileHandleForReading, until: .now() + .milliseconds(10)) == nil)
        let packet = Data("ok".utf8)
        stalled.fileHandleForWriting.write(packet)
        try! stalled.fileHandleForWriting.close()
        precondition(LocalStatus.output(stalled.fileHandleForReading, until: .now() + 1) == packet)
        try! stalled.fileHandleForReading.close()
        let cancelled = CheckCancellation()
        cancelled.cancel()
        precondition(LocalStatus.run("/dev/null", [], timeout: 1, cancellation: cancelled) == nil)

        var state = NetworkSnapshot()
        let now = Date()
        state.lastTailscale = now
        state.tailscale = .online
        state.lastInternet = now
        state.internet = .online
        state.expire(at: now.addingTimeInterval(25))
        precondition(state.tailscale == .unknown && state.internet == .online)
        state.expire(at: now.addingTimeInterval(45))
        precondition(state.internet == .unknown && state.lastInternet == nil)

        var before = InterfaceSample(time: 1)
        before.add("en0", 5_000_000_000, 10)
        before.add("utun1", 50, 10)
        var after = InterfaceSample(time: 3)
        after.add("en0", 5_000_002_000, 30)
        after.add("utun1", 2050, 30)
        after.update(&state, since: before)
        precondition(state.downloadBps == 1000 && state.uploadBps == 10 && state.interface == "en0")
        after.add("en0", 0, 40)
        after.update(&state, since: before)
        precondition(state.downloadBps == nil && state.uploadBps == nil)

        let monitor = NetworkMonitor()
        monitor.refresh()
        precondition(monitor.web == nil && monitor.statusToken == nil)
    }
}

// Sideband counters are valid only for the Connect process and tunnel that
// emitted them. Reject malformed events without changing the connection phase.
struct LinkStats: Decodable {
    let v, phoneUs: Int
    let via: String
    let active, pending, dns, limit, lanes: Int
    let busy, up, down: UInt64
    let iface, link: String
    let primary: Bool
    let tcp, udp: Int?
    let udpShared: Bool?

    static func parse(_ raw: String) -> LinkStats? {
        guard raw.utf8.count <= 512, let row = try? JSONDecoder().decode(Self.self, from: Data(raw.utf8)),
              row.v == 1, ["direct", "mux"].contains(row.via),
              (0...1_500_000).contains(row.phoneUs), (16...32768).contains(row.limit),
              (0...32768).contains(row.active), (0...row.active).contains(row.pending),
              (0...row.active).contains(row.dns), (0...4).contains(row.lanes),
              (0...row.active).contains(row.tcp ?? 0), (0...row.active).contains(row.udp ?? 0),
              row.via == "mux" ? row.active <= row.limit : (row.lanes == 0 && row.limit <= 192),
              row.udpShared != true || row.lanes > 0,
              [row.iface, row.link].allSatisfy({ name in
                  (0...15).contains(name.utf8.count) && name.utf8.allSatisfy {
                      (48...57).contains($0) || (65...90).contains($0) || (97...122).contains($0)
                  }
              }) else { return nil }
        if let tcp = row.tcp, let udp = row.udp, tcp + udp != row.active { return nil }
        return row
    }
}

struct LinkHistory {
    private(set) var latest: LinkStats?
    private(set) var download: Double?
    private(set) var upload: Double?
    private(set) var time: TimeInterval = 0
    private(set) var date: Date?
    // Recent phone checks. A missed one counts as a timeout. A stretch without
    // any report stays visible as an attempt without a result.
    private(set) var replies: [PeerSample] = []
    private(set) var misses = 0
    private let started: TimeInterval

    // Three checks fit into this time, so nothing fresh is left after it.
    static let patience: TimeInterval = 9

    init(startedAt: TimeInterval = 0) { started = startedAt }

    // Time without a report, counted from the start for a new connection.
    func silence(at now: TimeInterval) -> TimeInterval { max(0, now - max(time, started)) }

    var lastReply: Date? {
        replies.last { if case .reply = $0.result { return true } else { return false } }?.at
    }

    private mutating func remember(_ result: PeerPingResult, at date: Date) {
        replies = replies.suffix(9) + [PeerSample(result: result, path: nil, at: date)]
    }

    mutating func record(_ row: LinkStats, at now: TimeInterval, date: Date = Date()) {
        if row.phoneUs > 0 {
            misses = 0
            remember(.reply(latencyMs: max(1, Int((Double(row.phoneUs) / 1000).rounded())), path: "phone"), at: date)
        } else {
            misses += 1
            remember(.loss, at: date)
        }
        defer {
            latest = row
            time = now
            self.date = date
        }
        let elapsed = now - time
        download = nil
        upload = nil
        guard let old = latest, elapsed > 0, elapsed <= Self.patience,
              row.iface == old.iface, row.link == old.link,
              row.down >= old.down, row.up >= old.up else { return }
        download = Double(row.down - old.down) / elapsed
        upload = Double(row.up - old.up) / elapsed
    }

    // Old counters disappear. The replies and the time of the last report stay.
    mutating func expire(at now: TimeInterval) {
        guard latest != nil, now < time || now - time > Self.patience else { return }
        if let last = date { remember(.unknown, at: last.addingTimeInterval(Self.patience)) }
        latest = nil
        download = nil
        upload = nil
        date = nil
    }
}
