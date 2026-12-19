import AppKit
import Darwin
import Network

enum NetworkState: Equatable {
    case unknown, online, offline, captive, stopped, needsLogin, missing, degraded
}

struct NetworkSnapshot {
    var internet: NetworkState = .unknown
    var tailscale: NetworkState = .unknown
    var downloadBps: Double?
    var uploadBps: Double?
    var interface: String?
    var lastInternet: Date?
    var lastTailscale: Date?
    var checking = false

    mutating func expire(at now: Date) {
        if let date = lastInternet, !(0..<45).contains(now.timeIntervalSince(date)) {
            internet = .unknown
            lastInternet = nil
        }
        if let date = lastTailscale, !(0..<25).contains(now.timeIntervalSince(date)) {
            tailscale = .unknown
            lastTailscale = nil
        }
    }
}

// Use fresh responses, never follow redirects or download a portal's body.
// URLSession calls this delegate on its own serial queue.
private final class WebCheck: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    private static let endpoints = [
        "https://www.gstatic.com/generate_204",
        "https://cp.cloudflare.com/generate_204"
    ]
    private let completion: (NetworkState) -> Void
    private var codes: [Int: Int] = [:]

    init(completion: @escaping (NetworkState) -> Void) {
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
        for endpoint in Self.endpoints {
            var request = URLRequest(url: URL(string: endpoint)!)
            request.setValue("no-cache, no-store", forHTTPHeaderField: "Cache-Control")
            session.dataTask(with: request).resume()
        }
        return session
    }

    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        codes[task.taskIdentifier] = response.statusCode
        completionHandler(nil)
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
                    completionHandler: @escaping (URLSession.ResponseDisposition) -> Void) {
        codes[dataTask.taskIdentifier] = (response as? HTTPURLResponse)?.statusCode ?? 0
        completionHandler(.cancel)
    }

    private var finished = 0
    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        if codes[task.taskIdentifier] == nil { codes[task.taskIdentifier] = 0 }
        finished += 1
        if finished == Self.endpoints.count {
            completion(Self.classify(Array(codes.values)))
            session.finishTasksAndInvalidate()
        }
    }
}

private struct LocalStatus: Decodable {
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

    // Prefer Homebrew's CLI over the GUI and wrappers. Never change profiles
    // or start a login.
    private static var executable: String? {
        let paths = [
            "/opt/homebrew/opt/tailscale/bin/tailscale",
            "/opt/homebrew/bin/tailscale",
            "/usr/local/opt/tailscale/bin/tailscale",
            "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
        ]
        return paths.first(where: { FileManager.default.isExecutableFile(atPath: $0) })
    }

    static func read() -> NetworkState {
        guard let path = executable else { return .missing }
        guard let data = run(path, ["status", "--json", "--peers=false"]) else { return .unknown }
        return classify(data)
    }

    static func pingArguments(_ ip: String) -> [String]? {
        guard (10...15).contains(ip.utf8.count) else { return nil }
        let bytes = ip.split(separator: ".", omittingEmptySubsequences: false).compactMap { UInt8($0) }
        guard bytes.count == 4, bytes[0] == 100, (64...127).contains(bytes[1]),
              bytes.map({ String($0) }).joined(separator: ".") == ip else { return nil }
        return ["ping", "--tsmp", "--c=1", "--timeout=12s", ip]
    }

    static func ping(_ ip: String) -> Double? {
        guard let args = pingArguments(ip), let path = executable,
              let data = run(path, args, timeout: 13) else { return nil }
        return latency(data)
    }

    // The CLI also exits successfully for the local address. Accept only a
    // single pong and its rounded TSMP duration, never process startup time.
    static func latency(_ data: Data) -> Double? {
        guard let line = String(data: data, encoding: .utf8)?.trimmingCharacters(in: .newlines),
              line.hasPrefix("pong from "), line.contains(" via "),
              !line.contains("\n"), !line.contains("\r"),
              let separator = line.range(of: " in ", options: .backwards) else { return nil }
        let duration = line[separator.upperBound...]
        let milliseconds = duration.hasSuffix("ms")
        guard duration.hasSuffix("s"), let amount = Double(duration.dropLast(milliseconds ? 2 : 1)) else {
            return nil
        }
        let value = milliseconds ? amount : amount * 1000
        guard value.isFinite, value >= 0, value <= 12_000 else { return nil }
        return value.rounded()
    }

    private static func run(_ path: String, _ arguments: [String], timeout: Int = 3) -> Data? {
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
        do { try command.run() } catch { return nil }

        // Bound both pipe I/O and process exit. A stuck child can close stdout
        // early or leave its write end open. Only signal the spawned CLI.
        let deadline = DispatchTime.now() + .seconds(timeout)
        guard let data = output(pipe.fileHandleForReading, until: deadline),
              finished.wait(timeout: deadline) == .success else {
            if command.isRunning {
                command.terminate()
                if finished.wait(timeout: .now() + .milliseconds(200)) == .timedOut,
                   command.isRunning {
                    _ = Darwin.kill(command.processIdentifier, SIGKILL)
                }
            }
            return nil
        }
        guard command.terminationReason == .exit, command.terminationStatus == 0 else { return nil }
        return data
    }

    static func output(_ file: FileHandle, until deadline: DispatchTime) -> Data? {
        var event = pollfd(fd: file.fileDescriptor, events: Int16(POLLIN), revents: 0)
        var buffer = [UInt8](repeating: 0, count: 16384)
        var data = Data()
        while data.count <= 512 * 1024 {
            let now = DispatchTime.now().uptimeNanoseconds
            guard now < deadline.uptimeNanoseconds else { break }
            let remaining = Int32((deadline.uptimeNanoseconds - now) / 1_000_000)
            guard Darwin.poll(&event, 1, remaining) > 0 else { break }
            let count = Darwin.read(event.fd, &buffer, 16384)
            if count == 0 { return data }
            guard count > 0 else { break }
            data.append(contentsOf: buffer.prefix(count))
        }
        return nil
    }
}

// Read 64-bit counters at the physical Wi-Fi / Ethernet layer. Summing the
// tunnel and its transport would count relayed traffic twice.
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
    private var snapshot = NetworkSnapshot()
    private var timer: Timer?
    private var path: NWPathMonitor?
    private var sleeping = false
    private var automatic = false
    private var generation = 0
    private var sampling = false
    private var previous: InterfaceSample?
    private var readingStatus = false
    private var checkingPeer = false
    private var nextStatus: TimeInterval = 0
    private var nextWeb: TimeInterval = 0
    private var web: URLSession?
    private var webID = 0

    func start(automatic: Bool) {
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
    }

    func stop() {
        timer?.invalidate()
        timer = nil
        path?.cancel()
        path = nil
        NSWorkspace.shared.notificationCenter.removeObserver(self)
        clear()
    }

    func setAutomatic(_ enabled: Bool) {
        guard automatic != enabled else { return }
        automatic = enabled
        if enabled {
            nextWeb = 0
            check(manual: false)
        } else {
            cancelWeb()
            snapshot.internet = .unknown
            snapshot.lastInternet = nil
            publish()
        }
    }

    func refresh() { check(manual: true) }

    static func validPeer(_ input: String) -> Bool { LocalStatus.pingArguments(input) != nil }

    // Manual only. Neither the peer address nor the CLI's output is persisted.
    func checkPeer(_ ip: String, completion: @escaping (Double?) -> Void) {
        // A background status sample must never turn a requested ping into
        // an immediate failure. Each read-only command has its own timeout.
        guard timer != nil, !sleeping, !checkingPeer, Self.validPeer(ip) else {
            completion(nil)
            return
        }
        checkingPeer = true
        let epoch = generation
        DispatchQueue.global(qos: .utility).async { [weak self] in
            let latency = LocalStatus.ping(ip)
            DispatchQueue.main.async {
                self?.checkingPeer = false
                completion(self?.generation == epoch ? latency : nil)
            }
        }
    }

    // Reset immediately and let the next tick coalesce route changes.
    func networkChanged() {
        guard timer != nil, !sleeping else { return }
        clear()
        publish()
    }

    @objc private func sleep(_ notification: Notification) {
        sleeping = true
        clear()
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
        snapshot.checking = !sleeping && (web != nil || readingStatus)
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
        if !readingStatus && (manual || now >= nextStatus) {
            nextStatus = now + 15
            readingStatus = true
            let epoch = generation
            DispatchQueue.global(qos: .utility).async { [weak self] in
                let result = LocalStatus.read()
                DispatchQueue.main.async {
                    guard let self = self else { return }
                    self.readingStatus = false
                    guard self.generation == epoch else { return }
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
            web = WebCheck { [weak self] result in
                DispatchQueue.main.async {
                    guard let self = self, self.webID == id else { return }
                    self.web = nil
                    self.snapshot.internet = result
                    self.snapshot.lastInternet = Date()
                    self.publish()
                }
            }.start()
        }
        if manual || snapshot.checking != (web != nil || readingStatus) { publish() }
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
        precondition(local(#"{"BackendState":"Starting"}"#) == .unknown)
        precondition(local(#"{"BackendState":"Running"}"#) == .unknown)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":false}}"#) == .offline)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":true},"TailscaleIPs":["192.0.2.1"]}"#) == .online)
        precondition(local(#"{"BackendState":"Running","Self":{"Online":true},"TailscaleIPs":["192.0.2.1"],"Health":["warning"]}"#) == .degraded)
        precondition(local("{") == .unknown)

        precondition(validPeer("100.64.0.0") && validPeer("100.127.255.255"))
        for invalid in ["100.63.255.255", "100.128.0.0", "100.64.0.256", "100.064.0.1",
                        "100.64.1", "100..64.0.1", "100.64.+1.1", "100.64.0.1\n",
                        "100.64.0.1:80", "--help", "localhost", "::1", "192.0.2.1"] {
            precondition(!validPeer(invalid))
        }
        precondition(LocalStatus.pingArguments("100.64.1.2") ==
                     ["ping", "--tsmp", "--c=1", "--timeout=12s", "100.64.1.2"])
        func ping(_ duration: String) -> Double? {
            LocalStatus.latency(Data("pong from peer (100.64.1.2) via TSMP in \(duration)\n".utf8))
        }
        precondition(ping("0s") == 0 && ping("24ms") == 24 && ping("1.001s") == 1001)
        precondition(ping("10.132s") == 10132 && ping("12s") == 12000)
        precondition(ping("12.001s") == nil && ping("nan") == nil && ping("-1ms") == nil)
        precondition(LocalStatus.latency(Data("100.64.1.2 is local Tailscale IP".utf8)) == nil)
        precondition(LocalStatus.latency(Data("ping timed out".utf8)) == nil)

        let pipe = Pipe()
        let payload = Data("status".utf8)
        pipe.fileHandleForWriting.write(payload)
        pipe.fileHandleForWriting.closeFile()
        precondition(LocalStatus.output(pipe.fileHandleForReading, until: .now() + 1) == payload)
        let stalled = Pipe()
        precondition(LocalStatus.output(stalled.fileHandleForReading, until: .now() + .milliseconds(10)) == nil)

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
        after.add("en1", 100, 0)
        after.update(&state, since: before)
        precondition(state.downloadBps == nil && state.interface == "en0, en1")

        let monitor = NetworkMonitor()
        monitor.refresh()
        monitor.setAutomatic(true)
        var declined = false
        monitor.checkPeer("100.64.1.2") { declined = $0 == nil }
        precondition(declined && monitor.web == nil && !monitor.readingStatus && !monitor.checkingPeer)
    }
}
