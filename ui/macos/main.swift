import AppKit
import Darwin

#if NETWORK_FIXTURES
let korean = CommandLine.arguments.contains("--ko")
#else
let korean = Locale.preferredLanguages.first?.hasPrefix("ko") == true
#endif
let language = korean ? "ko" : "en"
func text(_ en: String, _ ko: String) -> String { korean ? ko : en }

func connectArguments(primary: Bool) -> [String] {
    ["-ui", "-lang", language] + (primary ? ["-mac-primary"] : [])
}

// Never send arbitrary field contents to the command stream.
func pairingCode(_ input: String) -> String? {
    let bytes = input.utf8.filter { $0 != 32 && $0 != 45 }
    guard bytes.count == 12, bytes.allSatisfy({ (48...57).contains($0) ||
        (65...70).contains($0) || (97...102).contains($0) }) else { return nil }
    return String(decoding: bytes, as: UTF8.self).uppercased()
}

enum Phase: String {
    case idle, pairing, invalid, searching, approval, connecting, tunnel, browser
    case disconnected, error, fatal, stopping

    var needsCode: Bool { self == .pairing || self == .invalid }
    var failed: Bool { self == .error || self == .fatal }
    var symbol: String {
        switch self {
        case .tunnel: return "link.circle.fill"
        case .browser: return "globe"
        case .approval, .pairing, .invalid: return "key.fill"
        case .error, .fatal: return "exclamationmark.triangle.fill"
        case .idle: return "link"
        default: return "ellipsis.circle"
        }
    }

    var title: String {
        switch self {
        case .idle: return text("Disconnected", "연결 안 됨")
        case .pairing: return text("Pair your phone", "휴대전화 등록")
        case .invalid: return text("Check your pairing code", "연결 코드를 확인하세요")
        case .searching: return text("Looking for your phone…", "휴대전화 찾는 중…")
        case .approval: return text("Approve on your phone", "휴대전화 승인 대기 중")
        case .connecting: return text("Connecting…", "연결 중…")
        case .tunnel: return text("Connected · All apps", "연결됨 · 모든 앱")
        case .browser: return text("Browser proxy ready", "브라우저 프록시 준비됨")
        case .disconnected: return text("Reconnecting…", "다시 연결 중…")
        case .error, .fatal: return text("Connection issue", "연결 문제")
        case .stopping: return text("Disconnecting…", "연결 해제 중…")
        }
    }

    func subtitle(_ detail: String, primary: Bool) -> String {
        switch self {
        case .idle where primary:
            return text("All apps · Temporary IPv4 default", "모든 앱 · 임시 IPv4 기본 경로 사용")
        case .idle, .searching, .disconnected:
            return detail.isEmpty ? text("Join the Wi-Fi shown on your phone.", "휴대전화에 표시된 Wi-Fi에 연결하세요.") : detail
        case .pairing, .invalid:
            return detail.isEmpty ? text("Enter the code shown on your phone.", "휴대전화의 12자리 코드를 입력하세요.") : detail
        case .approval:
            return text("Verify the laptop IP before approval.", "노트북 IP를 대조한 뒤 승인하세요.")
        case .connecting:
            return text("Check the system prompt.", "시스템 권한 요청을 확인하세요.")
        case .browser:
            return text("Check approval on your phone.", "휴대전화에서 승인 여부를 확인하세요.")
        case .tunnel:
            return primary ? text("Temporary IPv4 default active", "임시 IPv4 기본 경로 적용 중")
                           : text("TCP, UDP and ping via your phone", "휴대전화로 TCP, UDP, ping 전달 중")
        case .stopping:
            return text("Waiting for Connect to finish.", "Connect 종료를 기다리고 있습니다.")
        case .error, .fatal:
            return detail.isEmpty ? text("Try connecting again.", "다시 연결해 주세요.") : detail
        }
    }
}

struct Event {
    let phase: Phase
    let detail: String
    var stats: LinkStats?

    init?(_ bytes: [UInt8]) {
        let parts = String(decoding: bytes, as: UTF8.self)
            .split(separator: "\t", maxSplits: 2, omittingEmptySubsequences: false)
        guard parts.count == 3, parts[0] == "@zrelay" else { return nil }
        if parts[1] == "linkstats" {
            guard let row = LinkStats.parse(String(parts[2])) else { return nil }
            stats = row
            phase = .tunnel
            detail = ""
            return
        }
        guard let value = Phase(rawValue: String(parts[1])),
              value != .idle, value != .stopping else { return nil }
        phase = value
        detail = String(parts[2].prefix(1024))
    }
}

// A pipe read can split UTF-8 or include several lines. Discard oversized lines
// completely so that their suffixes cannot be mistaken for events.
struct Stream {
    private var line: [UInt8] = []
    private var overflow = false

    mutating func read(_ chunk: Data) -> [Event] {
        var events: [Event] = []
        for byte in chunk {
            if byte == 10 {
                if !overflow, let event = Event(line) { events.append(event) }
                line.removeAll(keepingCapacity: true)
                overflow = false
            } else if line.count < 8192 {
                line.append(byte)
            } else {
                overflow = true
            }
        }
        return events
    }
}

@MainActor
final class RelayApp: NSObject, NSApplicationDelegate {
    private let menu = NSMenu()
    private var item: NSStatusItem?
    private let monitor = NetworkMonitor()
    private let peers = PeerMonitor()
    private let panel = NetworkPanel()
    private var details: NetworkPanel?
    private var detailsWindow: NSWindow?
    private var snapshot = NetworkSnapshot()
    private var peer = PeerReadout()
    private var link = LinkHistory()
    private var connectedAt: TimeInterval?
    private let refreshItem = NSMenuItem()
    private let chooseItem = NSMenuItem()
    private let stopItem = NSMenuItem()
    private let automaticItem = NSMenuItem()
    private var automatic = false
    private var picker: CheckCancellation?
    private let phoneItem = NSMenuItem()
    private let connectItem = NSMenuItem()
    private let codeItem = NSMenuItem()
    private let replaceItem = NSMenuItem()
    private let retryItem = NSMenuItem()
    private let modeItem = NSMenuItem()
    private let checkItem = NSMenuItem()
    private let errorItem = NSMenuItem()
    private var phase = Phase.idle
    private var detail = ""
    private var primary = false
    private var worker: Process?
    private var input: FileHandle?
    private var diagnostic: CheckCancellation?
    private var quitting = false
    private var asking = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        item?.button?.imagePosition = .imageOnly
        // Accessory apps do not inherit the standard Edit menu. Make paste and
        // select-all available to the secure pairing field.
        let bar = NSMenu()
        let edit = NSMenu(title: text("Edit", "편집"))
        edit.addItem(withTitle: text("Paste", "붙여넣기"), action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: text("Select All", "모두 선택"), action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        let editItem = NSMenuItem()
        editItem.submenu = edit
        bar.addItem(editItem)
        NSApp.mainMenu = bar
        setupMenu()
        item?.menu = menu
        monitor.onUpdate = { [weak self] state in
            self?.snapshot = state
            self?.updateNetwork()
        }
        monitor.onReset = { [weak self] sleeping in
            guard let self = self else { return }
            self.link = LinkHistory()
            self.peer = PeerReadout()
            self.picker?.cancel()
            self.picker = nil
            self.cancelCheck()
            if !sleeping { self.peers.networkChanged() }
            self.refresh()
        }
        monitor.start(automatic: automatic)
        refresh()
        // The Mac app contains Connect. Start discovery immediately so a phone
        // approval can lead directly to the existing administrator-gated route
        // setup without a second helper installation or menu click.
        toggle()
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !flag { item?.button?.performClick(nil) }
        return true
    }

    private func setupMenu() {
        peers.onChange = { [weak self] sample in
            self?.peer = PeerReadout(sample)
            self?.updateNetwork()
        }
        menu.autoenablesItems = false
        let header = NSMenuItem()
        header.view = panel.view
        menu.addItem(header)
        phoneItem.image = NSImage(systemSymbolName: "iphone", accessibilityDescription: nil)
        phoneItem.isEnabled = false
        menu.addItem(phoneItem)
        menu.addItem(.separator())

        func add(_ row: NSMenuItem, _ name: String, _ icon: String?, _ action: Selector, key: String = "") {
            row.title = name
            row.target = self
            row.action = action
            row.keyEquivalent = key
            if let icon = icon { row.image = NSImage(systemSymbolName: icon, accessibilityDescription: nil) }
            menu.addItem(row)
        }
        add(chooseItem, "", "scope", #selector(choosePeer))
        add(stopItem, text("Stop peer ping", "기기 ping 중지"), "stop.circle", #selector(stopPeer))
        add(refreshItem, "", "arrow.triangle.2.circlepath", #selector(refreshNetwork))
        refreshItem.toolTip = text("Check Google and Cloudflare over HTTPS, read local Tailscale status and refresh the selected peer.",
                                   "Google과 Cloudflare의 HTTPS 응답과 로컬 Tailscale 상태, 선택한 기기의 ping을 확인합니다.")
        add(NSMenuItem(), text("Network details…", "네트워크 상세 정보…"), "chart.bar", #selector(showNetwork))
        add(automaticItem, text("Automatic HTTPS checks", "HTTPS 자동 확인"), nil, #selector(toggleAutomatic))
        automaticItem.toolTip = text("Contact Google and Cloudflare every 30 seconds while enabled. This may use mobile data.",
                                     "켜 두면 30초마다 Google과 Cloudflare에 요청을 보냅니다. 모바일 데이터를 사용할 수 있습니다.")
        menu.addItem(.separator())
        add(connectItem, "", "power", #selector(toggle))
        add(codeItem, text("Enter pairing code…", "연결 코드 입력…"), "key", #selector(pair))
        add(replaceItem, text("Replace paired phone…", "등록한 휴대전화 바꾸기…"), "person.crop.circle.badge.xmark", #selector(replacePairing))
        add(retryItem, text("Reconnect", "다시 연결"), "arrow.clockwise", #selector(retry), key: "r")
        add(errorItem, text("Show details…", "자세히 보기…"), "info.circle", #selector(showError))
        menu.addItem(.separator())
        add(modeItem, text("Tailscale compatibility", "Tailscale 호환 모드"), nil, #selector(toggleMode))
        modeItem.toolTip = text("Disconnect to change modes. Requires All apps. Temporarily changes the IPv4 default.",
                                "연결을 해제한 뒤 변경하세요. 모든 앱 모드에서 임시 IPv4 기본 경로를 설정합니다.")
        add(checkItem, "", "stethoscope", #selector(check))
        checkItem.toolTip = text("Connect in Tailscale compatibility mode to check the Homebrew daemon.",
                                 "Tailscale 호환 모드로 연결하면 Homebrew 데몬을 검사할 수 있습니다.")
        menu.addItem(.separator())
        add(NSMenuItem(), text("Quit zRelay", "zRelay 종료"), nil, #selector(quit), key: "q")
    }

    private func refresh() {
        let running = worker != nil
        let available = running && phase != .stopping && phase != .fatal
        let needsIP = [Phase.approval, .connecting, .browser, .tunnel].contains(phase)
        phoneItem.isHidden = !needsIP || detail.isEmpty
        phoneItem.title = phoneItem.isHidden ? "" : text("Phone · ", "휴대전화 · ") + String(detail.prefix(45))
        updateNetwork()
        connectItem.title = running ? text("Disconnect", "연결 해제") : text("Connect", "연결")
        connectItem.isEnabled = !running || available
        codeItem.isHidden = !available || !phase.needsCode
        replaceItem.isHidden = !available || phase.needsCode
        replaceItem.isEnabled = available && !phase.needsCode
        retryItem.isEnabled = available && !phase.needsCode
        errorItem.isHidden = !phase.failed
        modeItem.state = primary ? .on : .off
        modeItem.isEnabled = !running
        checkItem.title = diagnostic == nil ? text("Check Tailscale control path…", "Tailscale 제어 경로 검사…") : text("Checking…", "검사 중…")
        checkItem.isEnabled = available && primary && phase == .tunnel && diagnostic == nil
    }

    private func updateNetwork() {
        let now = ProcessInfo.processInfo.systemUptime
        link.expire(at: now)
        let value = StatusReadout(phase: phase, subtitle: phase.subtitle(detail, primary: primary),
                                  duration: connectedAt.map { now - $0 }, network: snapshot, history: link,
                                  peer: peer, automatic: automatic)
        panel.update(value)
        // Keep the detached details view current even while it is hidden. This
        // prevents a stopped peer or reset tunnel from reappearing stale.
        details?.update(value)
        if let button = item?.button {
            button.image = panel.image(value)
            button.toolTip = value.summary
            button.setAccessibilityLabel(value.summary)
        }
        refreshItem.title = snapshot.checking ? text("Checking network…", "네트워크 확인 중…") :
            text("Refresh network and ping", "네트워크 및 ping 새로 고침")
        refreshItem.isEnabled = !snapshot.checking
        chooseItem.title = picker != nil ? text("Reading devices…", "기기 목록 확인 중…") :
            text("Choose a Tailscale device…", "Tailscale 기기 선택…")
        chooseItem.isEnabled = picker == nil
        stopItem.isHidden = !peer.selected
        automaticItem.state = automatic ? .on : .off
    }

    @objc private func refreshNetwork() {
        monitor.refresh()
        if peer.selected { peers.refresh() }
    }

    @objc private func toggleAutomatic() {
        automatic.toggle()
        monitor.setAutomatic(automatic)
        updateNetwork()
    }

    @objc private func showNetwork() {
        if detailsWindow == nil {
            let content = NetworkPanel(detail: true)
            let window = NSWindow(contentRect: content.view.bounds, styleMask: [.titled, .closable, .miniaturizable],
                                  backing: .buffered, defer: false)
            window.title = text("zRelay network details", "zRelay 네트워크 상세 정보")
            window.isReleasedWhenClosed = false
            window.contentView = content.view
            window.center()
            detailsWindow = window
            details = content
        }
        updateNetwork()
        NSApp.activate(ignoringOtherApps: true)
        detailsWindow?.makeKeyAndOrderFront(nil)
    }

    @objc private func choosePeer() {
        guard picker == nil else { return }
        let token = CheckCancellation()
        picker = token
        updateNetwork()
        PeerMonitor.loadPeers(cancellation: token) { [weak self] choices in
            guard let self = self, !self.quitting, self.picker === token else { return }
            self.picker = nil
            self.updateNetwork()
            self.promptForPeer(choices)
        }
    }

    private func promptForPeer(_ choices: [PeerChoice]) {
        let prompt = NSAlert()
        prompt.messageText = text("Monitor a Tailscale device", "Tailscale 기기 ping 측정")
        prompt.informativeText = text("Choose a device or enter its Tailscale IPv4 address. zRelay measures ping and checks the path until you stop or quit. The selection stays in memory.",
                                      "기기를 선택하거나 Tailscale IPv4 주소를 입력하세요. 중지하거나 앱을 종료할 때까지 ping과 경로를 확인합니다. 선택은 메모리에만 보관합니다.")
        let box = NSView(frame: NSRect(x: 0, y: 0, width: 320, height: 67))
        let list = NSPopUpButton(frame: NSRect(x: 0, y: 35, width: 320, height: 28), pullsDown: false)
        list.setAccessibilityLabel(text("Tailscale device", "Tailscale 기기"))
        for choice in choices { list.addItem(withTitle: choice.name + " · " + choice.ip) }
        if choices.isEmpty {
            list.addItem(withTitle: text("No devices found. Enter an IP below.", "기기를 찾을 수 없습니다. 아래에 IP를 입력하세요."))
            list.isEnabled = false
        }
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        field.placeholderString = text("Or enter a Tailscale IP · 100.x.x.x", "또는 Tailscale IP 입력 · 100.x.x.x")
        field.setAccessibilityLabel(text("Tailscale IPv4 address", "Tailscale IPv4 주소"))
        box.addSubview(list)
        box.addSubview(field)
        prompt.accessoryView = box
        prompt.addButton(withTitle: text("Start ping", "ping 시작"))
        prompt.addButton(withTitle: text("Cancel", "취소"))
        prompt.window.initialFirstResponder = choices.isEmpty ? field : list
        NSApp.activate(ignoringOtherApps: true)
        guard prompt.runModal() == .alertFirstButtonReturn else { return }
        let input = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        let index = list.indexOfSelectedItem
        let accepted = input.isEmpty && choices.indices.contains(index) ?
            peers.select(choices[index]) : peers.select(input)
        if !accepted {
            show("Tailscale", text("Select a known device or enter its Tailscale IPv4 address.",
                                   "목록에서 기기를 선택하거나 Tailscale IPv4 주소를 입력하세요."), warning: true)
        }
    }

    @objc private func stopPeer() { peers.stop() }

    private func display(_ value: Phase, _ message: String = "") {
        if value != .tunnel { cancelCheck() }
        if phase != value {
            if value == .tunnel || phase == .tunnel || value == .browser || phase == .browser {
                monitor.networkChanged()
            }
            link = LinkHistory()
            connectedAt = (value == .tunnel || value == .browser) ? ProcessInfo.processInfo.systemUptime : nil
        }
        phase = value
        detail = message
        refresh()
    }

    @objc private func toggleMode() {
        guard worker == nil else { return }
        primary.toggle()
        refresh()
    }

    @objc private func toggle() {
        guard worker == nil else { disconnect(); return }
        let process = Process()
        let upstream = Pipe()
        let downstream = Pipe()
        process.executableURL = Bundle.main.url(forResource: "zRelay-Connect", withExtension: nil)
        guard process.executableURL != nil else {
            display(.fatal, text("Missing zRelay-Connect in the app.", "앱에 zRelay-Connect가 없습니다."))
            showError()
            return
        }
        process.arguments = connectArguments(primary: primary)
        process.standardInput = upstream
        process.standardOutput = downstream
        process.standardError = FileHandle.nullDevice
        do {
            try process.run()
        } catch {
            display(.fatal, error.localizedDescription)
            showError()
            return
        }
        worker = process
        input = upstream.fileHandleForWriting
        display(.searching)

        // Drain stdout before processing termination so the last failure survives
        // a fast exit. Only the main queue changes the menu or writes commands.
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            var stream = Stream()
            while true {
                let bytes = downstream.fileHandleForReading.availableData
                if bytes.isEmpty { break }
                for event in stream.read(bytes) {
                    DispatchQueue.main.async { [weak self] in self?.handle(event, from: process) }
                }
            }
            process.waitUntilExit()
            DispatchQueue.main.async { [weak self] in self?.finished(process) }
        }
    }

    private func handle(_ event: Event, from process: Process) {
        guard worker === process, phase != .stopping || event.phase == .fatal else { return }
        if let row = event.stats {
            guard phase == .tunnel else { return }
            link.record(row, at: ProcessInfo.processInfo.systemUptime)
            updateNetwork()
            return
        }
        display(event.phase, event.detail)
        if event.phase.needsCode { pair() }
    }

    private func finished(_ process: Process) {
        guard worker === process else { return }
        worker = nil
        try? input?.close()
        input = nil
        if phase == .fatal {
            refresh()
        } else if process.terminationStatus != 0 || phase != .stopping {
            display(.fatal, text("Connect stopped unexpectedly.", "Connect가 예기치 않게 종료되었습니다."))
        } else {
            display(.idle)
        }
        if quitting {
            if phase == .fatal { showError() }
            NSApp.reply(toApplicationShouldTerminate: true)
        }
    }

    private func send(_ line: String) {
        guard let pipe = input else { return }
        do {
            try pipe.write(contentsOf: Data((line + "\n").utf8))
        } catch {
            try? pipe.close()
            input = nil
            display(.fatal, text("Lost contact with Connect.", "Connect와의 통신이 끊겼습니다."))
        }
    }

    @objc private func retry() {
        guard retryItem.isEnabled else { return }
        display(.searching)
        send("r")
    }

    @objc private func replacePairing() {
        guard replaceItem.isEnabled else { return }
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = text("Replace paired phone?", "등록한 휴대전화를 바꿀까요?")
        alert.informativeText = text("This clears the saved phone and Mac registration. You will enter the new phone's pairing code next.",
                                     "저장한 휴대전화와 Mac 등록을 지웁니다. 다음 화면에서 새 휴대전화의 연결 코드를 입력합니다.")
        alert.addButton(withTitle: text("Replace", "바꾸기"))
        alert.addButton(withTitle: text("Cancel", "취소"))
        NSApp.activate(ignoringOtherApps: true)
        guard alert.runModal() == .alertFirstButtonReturn else { return }
        display(.pairing)
        send("pair")
    }

    private func disconnect() {
        guard worker != nil, phase != .stopping, phase != .fatal else { return }
        display(.stopping)
        send("q")
    }

    @objc private func pair() {
        guard !asking, phase.needsCode, let process = worker else { return }
        asking = true
        defer { asking = false }
        var invalid = phase == .invalid
        while worker === process && phase.needsCode {
            let prompt = NSAlert()
            prompt.messageText = invalid ? Phase.invalid.title : Phase.pairing.title
            let reason = detail.isEmpty ? text("Enter the 12 characters shown in zRelay on your phone (0–9 and A–F).",
                                                "휴대전화의 zRelay에 표시된 숫자와 A~F로 구성된 12자리 연결 코드를 입력하세요.") : detail
            prompt.informativeText = reason
            let field = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 265, height: 26))
            field.placeholderString = "XXXX-XXXX-XXXX"
            prompt.accessoryView = field
            prompt.addButton(withTitle: text("Pair", "등록"))
            prompt.addButton(withTitle: text("Cancel", "취소"))
            prompt.window.initialFirstResponder = field
            NSApp.activate(ignoringOtherApps: true)
            guard prompt.runModal() == .alertFirstButtonReturn, worker === process, phase.needsCode else { return }
            guard let code = pairingCode(field.stringValue) else { invalid = true; continue }
            field.stringValue = ""
            display(.searching)
            send(code)
        }
    }

    private func show(_ heading: String, _ body: String, warning: Bool = false) {
        let alert = NSAlert()
        alert.alertStyle = warning ? .warning : .informational
        alert.messageText = heading
        alert.informativeText = body
        alert.addButton(withTitle: text("OK", "확인"))
        NSApp.activate(ignoringOtherApps: true)
        alert.runModal()
    }

    @objc private func showError() {
        show(phase.title, phase.subtitle(detail, primary: primary), warning: true)
    }

    private func cancelCheck() {
        diagnostic?.cancel()
        diagnostic = nil
    }

    // Keep the compatibility-mode diagnostic user-initiated and independent
    // from routine local status reads and the selected device's ICMP samples.
    @objc private func check() {
        guard checkItem.isEnabled else { return }
        guard let url = Bundle.main.url(forResource: "Check", withExtension: "command") else {
            show("Tailscale", text("Check.command is missing.", "Check.command가 없습니다."), warning: true)
            return
        }
        let token = CheckCancellation()
        diagnostic = token
        refresh()
        DispatchQueue.global(qos: .utility).async { [weak self] in
            let result = LocalStatus.capture(url.path, ["-lang", language], timeout: 30, cancellation: token)
            let message = result.map {
                String(decoding: $0.data.prefix(4096), as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            } ?? text("The connection check timed out or could not run.", "검사 시간이 초과됐거나 실행할 수 없습니다.")
            DispatchQueue.main.async { [weak self] in
                guard let self = self, self.diagnostic === token else { return }
                self.diagnostic = nil
                self.refresh()
                self.show("Tailscale", message, warning: result?.success != true)
            }
        }
    }

    @objc private func quit() { NSApp.terminate(nil) }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        quitting = true
        monitor.stop()
        picker?.cancel()
        peers.stop()
        cancelCheck()
        guard worker != nil else { return .terminateNow }
        disconnect()
        return .terminateLater
    }

    // Exercise actual menu controls on the Mac runner without starting a tunnel.
    func selfTest() {
        setupMenu()
        refresh()
        precondition(modeItem.state == .off && modeItem.isEnabled && !checkItem.isEnabled)
        toggleMode()
        precondition(modeItem.state == .on)
        worker = Process()
        let pipe = Pipe()
        input = pipe.fileHandleForWriting
        display(.pairing)
        precondition(!codeItem.isHidden && replaceItem.isHidden && !retryItem.isEnabled && !modeItem.isEnabled)
        display(.browser)
        precondition(!checkItem.isEnabled && codeItem.isHidden && !replaceItem.isHidden && replaceItem.isEnabled)
        display(.tunnel, "192.168.49.1")
        precondition(checkItem.isEnabled && !phoneItem.isHidden && phoneItem.title.contains("192.168.49.1"))
        let stats = Event(Array(("@zrelay\tlinkstats\t" + testStats).utf8))!
        handle(stats, from: worker!)
        precondition(phase == .tunnel && link.latest?.active == 6 && detail == "192.168.49.1")
        // Exercise Stop with a detached, hidden detail view. No live ping runs.
        let hidden = NetworkPanel(detail: true)
        details = hidden
        peer.selected = true
        peer.device = "Sample peer"
        peer.history = [PeerSample(result: .reply(latencyMs: 238, path: "ICMP"), path: "Direct", at: Date())]
        updateNetwork()
        let fields = hidden.view.subviews.compactMap { $0 as? NSTextField }
        precondition(fields.contains { $0.stringValue == "Sample peer" })
        precondition(hidden.hasPingHistory)
        stopPeer()
        precondition(!fields.contains { $0.stringValue == "Sample peer" || $0.toolTip == "Sample peer" })
        precondition(!hidden.hasPingHistory && stopItem.isHidden && link.latest?.active == 6)
        retry()
        handle(stats, from: worker!)
        precondition(link.latest == nil)
        precondition(phase == .searching && !checkItem.isEnabled)
        disconnect()
        precondition(phase == .stopping && !connectItem.isEnabled)
        try! pipe.fileHandleForWriting.close()
        precondition(pipe.fileHandleForReading.readDataToEndOfFile() == Data("r\nq\n".utf8))
    }
}

let testStats = #"{"v":1,"phoneUs":12500,"via":"mux","active":6,"pending":2,"dns":1,"limit":32768,"busy":7,"lanes":2,"iface":"utun3","link":"en0","primary":true,"up":2000,"down":5000,"tcp":4,"udp":2,"udpShared":true}"#

func checkProtocol() {
    var history = LinkHistory()
    let sample = LinkStats.parse(testStats)!
    precondition(LinkStats.parse(testStats.replacingOccurrences(of: "mux", with: "other")) == nil)
    precondition(LinkStats.parse(testStats.replacingOccurrences(of: "32768", with: "-1")) == nil)
    history.record(sample, at: 1)
    precondition(history.download == nil && history.upload == nil)
    let next = LinkStats.parse(testStats.replacingOccurrences(of: "5000", with: "9000"))!
    history.record(next, at: 3)
    precondition(history.download == 2000 && history.upload == 0)
    history.expire(at: 13)
    precondition(history.latest == nil && history.download == nil)
    precondition(pairingCode("0123-4567-89ab") == "0123456789AB")
    precondition(pairingCode("0123456789AB\nq") == nil && pairingCode("0123456789AZ") == nil)
    precondition(connectArguments(primary: false) == ["-ui", "-lang", language])
    precondition(connectArguments(primary: true).last == "-mac-primary")
    var stream = Stream()
    let data = Data("other\n@zrelay\tfake\t\n@zrelay\tpairing\t\n@zrelay\terror\t연결 실패\n".utf8)
    let events = data.flatMap { stream.read(Data([$0])) }
    precondition(events.count == 2 && events.first?.phase == .pairing && events.last?.detail == "연결 실패")
    precondition(stream.read(Data((String(repeating: "a", count: 8200) + "@zrelay\ttunnel\t\n").utf8)).isEmpty)
    precondition(stream.read(Data("@zrelay\tbrowser\t1\n@zrelay\tdisconnected\t\n".utf8)).count == 2)
}

signal(SIGPIPE, SIG_IGN)
MainActor.assumeIsolated {
    let app = NSApplication.shared
    #if NETWORK_FIXTURES
    renderFixtures()
    #else
    let controller = RelayApp()
    if CommandLine.arguments.dropFirst().first == "--self-test" {
        checkProtocol()
        NetworkPanel.selfTest()
        NetworkMonitor.selfTest()
        PeerMonitor.selfTest()
        controller.selfTest()
        print("zRelay macOS menu, network status, pairing and event stream passed")
    } else {
        app.setActivationPolicy(.accessory)
        app.delegate = controller
        withExtendedLifetime(controller) { app.run() }
    }
    #endif
}
