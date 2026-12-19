import AppKit
import Darwin

let korean = Locale.preferredLanguages.first?.hasPrefix("ko") == true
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
    case disconnected, recovering, error, fatal, stopping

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
        case .disconnected, .recovering: return text("Reconnecting…", "다시 연결 중…")
        case .error, .fatal: return text("Connection issue", "연결 문제")
        case .stopping: return text("Disconnecting…", "연결 해제 중…")
        }
    }

    func subtitle(_ detail: String, primary: Bool) -> String {
        switch self {
        case .idle where primary:
            return text("All apps · Temporary IPv4 default", "모든 앱 · 임시 IPv4 기본 경로 사용")
        case .idle, .searching, .disconnected:
            return text("Join the Wi-Fi shown on your phone.", "휴대전화에 표시된 Wi-Fi에 연결하세요.")
        case .pairing, .invalid:
            return text("Enter the code shown on your phone.", "휴대전화의 12자리 코드를 입력하세요.")
        case .approval:
            return text("Verify the laptop IP before approval.", "노트북 IP를 대조한 뒤 승인하세요.")
        case .recovering:
            return text("Checking the same phone and approval…", "같은 휴대전화와 연결 승인을 다시 확인 중…")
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

enum Repair: String { case done, error, restored }
enum Streaming: String { case ready, closed, error }

struct Event {
    var repair: Repair?
    var phoneMicroseconds: Int?
    var manualChecks = false
    var streaming: Streaming?
    let phase: Phase
    let detail: String

    init?(_ bytes: [UInt8]) {
        let parts = String(decoding: bytes, as: UTF8.self)
            .split(separator: "\t", maxSplits: 2, omittingEmptySubsequences: false)
        guard parts.count == 3, parts[0] == "@zrelay" else { return nil }
        if parts[1] == "repair", let state = Repair(rawValue: String(parts[2])) {
            repair = state
            phase = .idle
            detail = ""
            return
        }
        if parts[1] == "latency", let us = Int(parts[2]), (0...1_500_000).contains(us) {
            phoneMicroseconds = us
            phase = .idle
            detail = ""
            return
        }
        if parts[1] == "checks", parts[2] == "manual" {
            manualChecks = true
            phase = .idle
            detail = ""
            return
        }
        if parts[1] == "streaming", let state = Streaming(rawValue: String(parts[2])) {
            streaming = state
            phase = .idle  // Sideband events never change the connection phase.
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
    private let titleLabel = NSTextField(labelWithString: "")
    private let detailLabel = NSTextField(labelWithString: "")
    private let phoneItem = NSMenuItem()
    private let connectItem = NSMenuItem()
    private let codeItem = NSMenuItem()
    private let retryItem = NSMenuItem()
    private let modeItem = NSMenuItem()
    private let checkItem = NSMenuItem()
    private let errorItem = NSMenuItem()
    private let repairItem = NSMenuItem()
    private let peerItem = NSMenuItem()
    private var repairStart: TimeInterval?
    private var repairMessage: String?
    private var repairSequence = 0
    private var pingSequence = 0
    private var checkingPeer = false
    private var phoneMs: Double?
    private let streamItem = NSMenuItem()
    private var streamOpen = false
    private var streamBusy = false
    private let monitor = NetworkMonitor()
    private let panel = NetworkPanel()
    private var snapshot = NetworkSnapshot()
    private let refreshItem = NSMenuItem()
    private let autoItem = NSMenuItem()
    private let ratesItem = NSMenuItem()
    private var limited = false
    private var automatic = !UserDefaults.standard.bool(forKey: "DisableWebChecks")
    private var rates = !UserDefaults.standard.bool(forKey: "HideRates")
    private var phase = Phase.idle
    private var detail = ""
    private var primary = false
    private var worker: Process?
    private var input: FileHandle?
    private var diagnostic: Process?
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
        monitor.onUpdate = { [weak self] value in
            self?.snapshot = value
            self?.updateNetwork()
        }
        monitor.start(automatic: automatic)
        refresh()
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !flag { item?.button?.performClick(nil) }
        return true
    }

    private func setupMenu() {
        menu.autoenablesItems = false
        let header = NSMenuItem()
        let view = NSView(frame: NSRect(x: 0, y: 0, width: 316, height: 58))
        let image = NSImageView(frame: NSRect(x: 14, y: 11, width: 36, height: 36))
        image.image = NSApp.applicationIconImage
        image.imageScaling = .scaleProportionallyUpOrDown
        view.addSubview(image)
        titleLabel.frame = NSRect(x: 59, y: 29, width: 244, height: 19)
        titleLabel.font = .systemFont(ofSize: 14, weight: .semibold)
        detailLabel.frame = NSRect(x: 59, y: 10, width: 244, height: 17)
        detailLabel.font = .systemFont(ofSize: 12)
        detailLabel.textColor = .secondaryLabelColor
        for label in [titleLabel, detailLabel] {
            label.lineBreakMode = .byTruncatingTail
            view.addSubview(label)
        }
        header.view = view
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
        let networkItem = NSMenuItem()
        networkItem.view = panel.view
        menu.addItem(networkItem)
        add(refreshItem, "", "arrow.triangle.2.circlepath", #selector(refreshNetwork))
        refreshItem.toolTip = text("Check Google and Cloudflare over HTTPS and read local Tailscale status.",
                                   "Google과 Cloudflare에 HTTPS 요청을 보내고 이 Mac의 Tailscale 상태를 읽습니다.")
        menu.addItem(.separator())
        add(connectItem, "", "power", #selector(toggle))
        add(codeItem, text("Enter pairing code…", "연결 코드 입력…"), "key", #selector(pair))
        add(repairItem, "", "bolt", #selector(repair))
        repairItem.toolTip = text("Check the route and reopen UDP flows on demand. Calls and games may pause briefly. TCP connections stay open.",
                                   "경로를 점검하고 다음 패킷부터 UDP 연결을 새로 엽니다. 통화나 게임은 잠시 멈출 수 있습니다. TCP 연결은 유지합니다.")
        add(retryItem, text("Reconnect", "다시 연결"), "arrow.clockwise", #selector(retry), key: "r")
        add(streamItem, "", "play.rectangle", #selector(toggleStream))
        streamItem.toolTip = text("Private browser profile using the phone’s HTTP/HTTPS proxy. Other apps stay connected.",
                                  "휴대전화의 HTTP/HTTPS 프록시를 별도 브라우저 프로필에서 사용합니다. 다른 앱의 연결은 유지됩니다.")
        add(errorItem, text("Show details…", "자세히 보기…"), "info.circle", #selector(showError))
        menu.addItem(.separator())
        add(modeItem, text("Tailscale compatibility", "Tailscale 호환 모드"), nil, #selector(toggleMode))
        modeItem.toolTip = text("Disconnect to change modes. Requires All apps. Temporarily changes the IPv4 default.",
                                "연결을 해제한 뒤 변경하세요. 모든 앱 모드에서 임시 IPv4 기본 경로를 설정합니다.")
        add(peerItem, "", "timer", #selector(pingPeer))
        add(checkItem, "", "stethoscope", #selector(check))
        checkItem.toolTip = text("Connect in Tailscale compatibility mode to check the Homebrew daemon.",
                                 "Tailscale 호환 모드로 연결하면 Homebrew 데몬을 검사할 수 있습니다.")
        menu.addItem(.separator())
        add(autoItem, text("Check internet automatically", "인터넷 자동 확인"), nil, #selector(toggleAutomatic))
        autoItem.toolTip = text("Check Google and Cloudflare every 30 seconds and on network changes.",
                                "30초마다, 그리고 네트워크 변경 시 Google과 Cloudflare에 연결합니다.")
        add(ratesItem, text("Show speed in menu bar", "메뉴 막대에 속도 표시"), nil, #selector(toggleRates))
        menu.addItem(.separator())
        add(NSMenuItem(), text("Quit zRelay", "zRelay 종료"), nil, #selector(quit), key: "q")
    }

    private func refresh() {
        let running = worker != nil
        let available = running && phase != .stopping && phase != .fatal
        titleLabel.stringValue = phase.title
        detailLabel.stringValue = repairMessage ?? phase.subtitle(detail, primary: primary)
        detailLabel.toolTip = detailLabel.stringValue
        let needsIP = [Phase.approval, .connecting, .browser, .tunnel].contains(phase)
        phoneItem.isHidden = !needsIP || detail.isEmpty
        phoneItem.title = phoneItem.isHidden ? "" : text("Phone · ", "휴대전화 · ") + String(detail.prefix(45))
        updateNetwork()
        streamItem.isHidden = phase != .tunnel
        streamItem.isEnabled = available && phase == .tunnel && !streamBusy
        streamItem.title = streamBusy ? text("Please wait…", "잠시 기다려 주세요…") :
            (streamOpen ? text("Close CHZZK window", "치지직 창 닫기") :
                          text("Open CHZZK via web proxy", "치지직 열기 · 웹 프록시"))
        connectItem.title = running ? text("Disconnect", "연결 해제") : text("Connect", "연결")
        connectItem.isEnabled = !running || available
        codeItem.isHidden = !available || !phase.needsCode
        retryItem.isEnabled = available && !phase.needsCode
        retryItem.title = phase == .tunnel ? text("Reconnect all apps", "전체 다시 연결") : text("Reconnect", "다시 연결")
        repairItem.isHidden = phase != .tunnel
        repairItem.isEnabled = available && phase == .tunnel && repairStart == nil
        repairItem.title = repairStart == nil ? text("Quick repair · UDP", "빠른 복구 · UDP") :
            text("Checking the route…", "경로 확인 중…")
        peerItem.title = checkingPeer ? text("Waiting for peer…", "기기 응답 대기 중…") :
            text("Ping a Tailscale device…", "Tailscale 기기 ping…")
        peerItem.isEnabled = !checkingPeer && !quitting
        errorItem.isHidden = !phase.failed
        modeItem.state = primary ? .on : .off
        modeItem.isEnabled = !running
        checkItem.title = diagnostic == nil ? text("Check Tailscale…", "Tailscale 검사…") : text("Checking…", "검사 중…")
        checkItem.isEnabled = available && primary && phase == .tunnel && diagnostic == nil
    }

    private func updateNetwork() {
        panel.update(snapshot)
        let summary = ["zRelay", phase.title, text("Internet ", "인터넷 ") + snapshot.internet.label,
                       "Tailscale " + snapshot.tailscale.label, snapshot.interface ?? "",
                       "↓ " + NetworkPanel.rate(snapshot.downloadBps), "↑ " + NetworkPanel.rate(snapshot.uploadBps)]
            .filter { !$0.isEmpty }.joined(separator: " · ")
        item?.button?.image = panel.image(snapshot, phase: phase, rates: rates)
        item?.button?.toolTip = summary
        item?.button?.setAccessibilityLabel(summary)
        refreshItem.title = snapshot.checking ? text("Checking network…", "네트워크 확인 중…") :
            text("Check internet and Tailscale now", "인터넷과 Tailscale 지금 확인")
        autoItem.title = limited ? text("Manual checks · phone limit", "휴대전화 한도 적용 · 수동 확인") :
            text("Check internet automatically", "인터넷 자동 확인")
        autoItem.isEnabled = !limited
        autoItem.state = automatic && !limited ? .on : .off
        ratesItem.state = rates ? .on : .off
    }

    @objc private func refreshNetwork() { monitor.refresh() }

    @objc private func toggleAutomatic() {
        guard !limited else { return }
        automatic.toggle()
        UserDefaults.standard.set(!automatic, forKey: "DisableWebChecks")
        monitor.setAutomatic(automatic)
        updateNetwork()
    }

    @objc private func toggleRates() {
        rates.toggle()
        UserDefaults.standard.set(!rates, forKey: "HideRates")
        updateNetwork()
    }

    @objc private func repair() {
        guard phase == .tunnel, repairItem.isEnabled else { return }
        repairSequence += 1
        let id = repairSequence
        repairStart = ProcessInfo.processInfo.systemUptime
        repairMessage = text("Checking the phone and route…", "휴대전화와 경로 확인 중…")
        refresh()
        send("repair")
        DispatchQueue.main.asyncAfter(deadline: .now() + 15) { [weak self] in
            guard let self = self, self.repairSequence == id, self.repairStart != nil else { return }
            self.repairResult(.error)
        }
    }

    private func repairResult(_ result: Repair) {
        guard phase == .tunnel else { return }
        if result == .restored {
            guard repairStart == nil else { return }
            repairMessage = text("Temporary default restored", "임시 기본 경로 복원됨")
        } else {
            guard let start = repairStart else { return }
            repairStart = nil
            let duration = String(format: "%.2f s", ProcessInfo.processInfo.systemUptime - start)
            repairMessage = result == .done ? text("UDP reset · ", "UDP 초기화 완료 · ") + duration :
                text("Repair unconfirmed · check phone", "복구 미확인 · 휴대전화 확인 필요")
        }
        repairSequence += 1
        let id = repairSequence
        if result != .error { monitor.networkChanged() }
        refresh()
        DispatchQueue.main.asyncAfter(deadline: .now() + 12) { [weak self] in
            guard let self = self, self.repairSequence == id else { return }
            self.repairMessage = nil
            self.refresh()
        }
    }

    @objc private func pingPeer() {
        guard !checkingPeer else { return }
        let prompt = NSAlert()
        prompt.messageText = text("Ping a Tailscale device", "Tailscale 기기 ping")
        prompt.informativeText = text("Enter the other device’s Tailscale IPv4 address. Sends one TSMP ping and waits up to 12 seconds. The address is not saved.",
                                      "상대 기기의 Tailscale IPv4 주소를 입력하세요. TSMP ping을 한 번 보내고 최대 12초 기다립니다. 주소는 저장하지 않습니다.")
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 240, height: 26))
        field.placeholderString = "100.x.x.x"
        prompt.accessoryView = field
        prompt.window.initialFirstResponder = field
        prompt.addButton(withTitle: text("Ping", "측정"))
        prompt.addButton(withTitle: text("Cancel", "취소"))
        NSApp.activate(ignoringOtherApps: true)
        guard prompt.runModal() == .alertFirstButtonReturn else { return }
        let ip = field.stringValue.trimmingCharacters(in: .whitespacesAndNewlines)
        guard NetworkMonitor.validPeer(ip) else {
            show("Tailscale", text("Use an address from 100.64.0.0 through 100.127.255.255.",
                                   "100.64.0.0부터 100.127.255.255 사이의 주소를 입력하세요."), warning: true)
            return
        }
        pingSequence += 1
        let id = pingSequence
        let compare = phase == .tunnel
        checkingPeer = true
        phoneMs = nil
        refresh()
        let start = ProcessInfo.processInfo.systemUptime
        if compare { send("latency") }
        monitor.checkPeer(ip) { [weak self] latency in
            guard let self = self, self.pingSequence == id else { return }
            // Collect both results even when the peer responds first.
            let elapsed = ProcessInfo.processInfo.systemUptime - start
            let wait = compare && self.phoneMs == nil ? max(0, 1.65 - elapsed) : 0
            DispatchQueue.main.asyncAfter(deadline: .now() + wait) { [weak self] in
                guard let self = self, self.pingSequence == id, !self.quitting else { return }
                self.checkingPeer = false
                self.refresh()
                let peer = latency.map { String(format: "%.0f ms", $0) } ?? text("No verified reply", "응답 미확인")
                var body = text("Peer · TSMP   ", "상대 기기 · TSMP   ") + peer
                if compare {
                    let phone = self.phoneMs.map { String(format: "%.1f ms", $0) } ?? text("No verified reply", "응답 미확인")
                    body += text("\nPhone · signed HTTP   ", "\n휴대전화 · 서명된 HTTP   ") + phone
                }
                if latency == nil {
                    body += text("\n\nCheck the local login, peer address and route. A timeout or route change can also prevent measurement.",
                                 "\n\n로그인 상태, 상대 기기 주소와 경로를 확인하세요. 시간 초과나 경로 전환 중에도 측정이 실패할 수 있습니다.")
                }
                self.show(text("Tailscale round trip", "Tailscale 왕복 시간"), body)
            }
        }
    }

    @objc private func toggleStream() {
        guard streamItem.isEnabled, phase == .tunnel else { return }
        streamBusy = true
        refresh()
        send("stream")
    }

    private func display(_ value: Phase, _ message: String = "") {
        if limited && ![Phase.tunnel, .connecting, .recovering, .stopping].contains(value) {
            limited = false
            monitor.setAutomatic(automatic)
        }
        if phase != value {
            pingSequence += 1
            checkingPeer = false
            phoneMs = nil
        }
        if value != .tunnel {
            repairSequence += 1
            repairStart = nil
            repairMessage = nil
            cancelCheck()
            streamOpen = false
            streamBusy = false
        }
        if phase != value && (value == .tunnel || phase == .tunnel || value == .browser || phase == .browser) {
            monitor.networkChanged()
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
        if let result = event.repair {
            repairResult(result)
            return
        }
        if let us = event.phoneMicroseconds {
            if checkingPeer && phase == .tunnel { phoneMs = Double(us) / 1000 }
            return
        }
        if event.manualChecks {
            limited = true
            monitor.setAutomatic(false)
            updateNetwork()
            return
        }
        if let state = event.streaming {
            guard phase == .tunnel else { return }
            streamBusy = false
            streamOpen = state == .ready
            refresh()
            if state == .error {
                show(text("Could not open CHZZK", "치지직 창을 열 수 없습니다"),
                     text("Check phone approval and make sure Chrome, Edge or Chromium is installed.",
                          "휴대전화의 연결 승인과 Chrome, Edge 또는 Chromium 설치 여부를 확인하세요."), warning: true)
            }
            return
        }
        let reconnecting = event.phase == .connecting && (phase == .tunnel || phase == .recovering)
        display(reconnecting ? .recovering : event.phase, event.detail)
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
            prompt.informativeText = text("Enter the 12 characters shown in zRelay on your phone (0–9 and A–F).",
                                          "휴대전화의 zRelay에 표시된 숫자와 A~F로 구성된 12자리 연결 코드를 입력하세요.")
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
        show(phase.title, detailLabel.stringValue, warning: true)
    }

    private func cancelCheck() {
        if let process = diagnostic, process.isRunning { process.terminate() }
        diagnostic = nil
    }

    @objc private func check() {
        guard checkItem.isEnabled else { return }
        let process = Process()
        let result = Pipe()
        process.executableURL = Bundle.main.url(forResource: "Check", withExtension: "command")
        guard process.executableURL != nil else {
            show("Tailscale", text("Check.command is missing.", "Check.command가 없습니다."), warning: true)
            return
        }
        process.arguments = ["-lang", language]
        process.standardInput = FileHandle.nullDevice
        process.standardOutput = result
        process.standardError = FileHandle.nullDevice
        do {
            try process.run()
        } catch {
            show("Tailscale", error.localizedDescription, warning: true)
            return
        }
        diagnostic = process
        refresh()
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let bytes = result.fileHandleForReading.readDataToEndOfFile()
            process.waitUntilExit()
            let message = String(decoding: bytes.prefix(4096), as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
            DispatchQueue.main.async { [weak self] in
                guard let self = self, self.diagnostic === process else { return }
                self.diagnostic = nil
                self.refresh()
                self.show("Tailscale", message, warning: process.terminationStatus != 0)
            }
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 30) { [weak self] in
            guard let self = self, self.diagnostic === process else { return }
            self.cancelCheck()
            self.refresh()
            self.show("Tailscale", text("Connection check timed out.", "연결 검사 시간이 초과되었습니다."), warning: true)
        }
    }

    @objc private func quit() { NSApp.terminate(nil) }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        monitor.stop()
        guard worker != nil else { return .terminateNow }
        quitting = true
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
        precondition(!codeItem.isHidden && !retryItem.isEnabled && !modeItem.isEnabled)
        display(.browser)
        precondition(!checkItem.isEnabled && codeItem.isHidden && streamItem.isHidden)
        display(.tunnel, "192.168.49.1")
        precondition(checkItem.isEnabled && !phoneItem.isHidden && phoneItem.title.contains("192.168.49.1"))
        precondition(streamItem.isEnabled && !streamItem.isHidden && repairItem.isEnabled)
        repair()
        precondition(!repairItem.isEnabled && repairStart != nil && phase == .tunnel)
        handle(Event(Array("@zrelay\trepair\tdone".utf8))!, from: worker!)
        precondition(repairItem.isEnabled && repairStart == nil && phase == .tunnel)
        handle(Event(Array("@zrelay\trepair\trestored".utf8))!, from: worker!)
        precondition(phase == .tunnel && !repairItem.isHidden)
        precondition(Event(Array("@zrelay\tlatency\t10100".utf8))?.phoneMicroseconds == 10100)
        precondition(Event(Array("@zrelay\tlatency\t-1".utf8)) == nil)
        precondition(Event(Array("@zrelay\trepair\tinvalid".utf8)) == nil)
        handle(Event(Array("@zrelay\tchecks\tmanual".utf8))!, from: worker!)
        precondition(limited && !autoItem.isEnabled && autoItem.state == .off)
        toggleStream()
        precondition(streamBusy && !streamItem.isEnabled)
        handle(Event(Array("@zrelay\tstreaming\tready".utf8))!, from: worker!)
        precondition(phase == .tunnel && streamOpen && !streamBusy && streamItem.isEnabled)
        handle(Event(Array("@zrelay\tstreaming\tclosed".utf8))!, from: worker!)
        precondition(phase == .tunnel && !streamOpen)
        precondition(NetworkPanel.rate(1_280_000) == "1.3 MB/s")
        precondition(NetworkPanel.rate(nil) == "—" && NetworkPanel.rate(0) == "0 B/s")
        snapshot = NetworkSnapshot(internet: .online, tailscale: .needsLogin, downloadBps: 2_380_000,
                                   uploadBps: 320_000, interface: "en0", lastInternet: Date(), lastTailscale: Date())
        updateNetwork()
        if let directory = ProcessInfo.processInfo.environment["ZRELAY_UI_CAPTURE_DIR"] {
            let bar = panel.image(snapshot, phase: phase, rates: true)
            let image = NSImage(size: NSSize(width: 316, height: 147))
            image.lockFocus()
            NSColor.white.setFill()
            NSRect(x: 0, y: 0, width: 316, height: 147).fill()
            bar.draw(at: NSPoint(x: 89, y: 120), from: .zero, operation: .sourceOver, fraction: 1)
            panel.view.displayIgnoringOpacity(panel.view.bounds, in: NSGraphicsContext.current!)
            image.unlockFocus()
            let bitmap = NSBitmapImageRep(data: image.tiffRepresentation!)!
            let png = bitmap.representation(using: .png, properties: [:])!
            try! png.write(to: URL(fileURLWithPath: directory).appendingPathComponent("network.png"))
            print("Network panel", panel.view.bounds, "status image", bar.size)
            for view in panel.view.subviews { print(type(of: view), view.frame) }
        }
        handle(Event(Array("@zrelay\tconnecting\t192.168.49.1".utf8))!, from: worker!)
        precondition(phase == .recovering && streamItem.isHidden && !checkItem.isEnabled)
        handle(Event(Array("@zrelay\ttunnel\t192.168.49.1".utf8))!, from: worker!)
        precondition(phase == .tunnel && streamItem.isEnabled)
        retry()
        precondition(phase == .searching && !checkItem.isEnabled && !limited && autoItem.isEnabled)
        disconnect()
        precondition(phase == .stopping && !connectItem.isEnabled)
        try! pipe.fileHandleForWriting.close()
        precondition(pipe.fileHandleForReading.readDataToEndOfFile() == Data("repair\nstream\nr\nq\n".utf8))
    }
}

func checkProtocol() {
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
    let controller = RelayApp()
    if CommandLine.arguments.dropFirst().first == "--self-test" {
        checkProtocol()
        NetworkMonitor.selfTest()
        controller.selfTest()
        print("zRelay macOS menu, pairing and event stream passed")
    } else {
        app.setActivationPolicy(.accessory)
        app.delegate = controller
        withExtendedLifetime(controller) { app.run() }
    }
}
