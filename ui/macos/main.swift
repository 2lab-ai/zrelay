import AppKit
import CoreLocation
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
    guard input.utf8.count == 6, input.utf8.allSatisfy({ (48...57).contains($0) }) else { return nil }
    return input
}

// Keep accessory UI below the menu bar and outside the camera/notch safe area.
// These pure helpers are also exercised by the offline self-test.
func safeVisibleFrame(screenFrame: NSRect, visibleFrame: NSRect, safeAreaInsets: NSEdgeInsets) -> NSRect {
    let safe = NSRect(x: screenFrame.minX + safeAreaInsets.left,
                      y: screenFrame.minY + safeAreaInsets.bottom,
                      width: max(0, screenFrame.width - safeAreaInsets.left - safeAreaInsets.right),
                      height: max(0, screenFrame.height - safeAreaInsets.top - safeAreaInsets.bottom))
    return safe.intersection(visibleFrame)
}

func notchFallbackFrame(screenFrame: NSRect, visibleFrame: NSRect, safeAreaInsets: NSEdgeInsets,
                        size: NSSize = NSSize(width: 184, height: 48), margin: CGFloat = 8) -> NSRect? {
    guard safeAreaInsets.top > 0 else { return nil }
    let area = safeVisibleFrame(screenFrame: screenFrame, visibleFrame: visibleFrame,
                                safeAreaInsets: safeAreaInsets)
    guard !area.isNull, area.width >= size.width + margin * 2, area.height >= size.height + margin * 2 else { return nil }
    return NSRect(x: area.midX - size.width / 2, y: area.maxY - size.height - margin,
                  width: size.width, height: size.height)
}

func safeDetailFrame(screenFrame: NSRect, visibleFrame: NSRect, safeAreaInsets: NSEdgeInsets,
                     size: NSSize = NSSize(width: 530, height: 690), margin: CGFloat = 16) -> NSRect {
    let area = safeVisibleFrame(screenFrame: screenFrame, visibleFrame: visibleFrame,
                                safeAreaInsets: safeAreaInsets)
    guard !area.isNull else { return NSRect(origin: .zero, size: size) }
    let width = min(size.width, max(1, area.width - margin * 2))
    let height = min(size.height, max(1, area.height - margin * 2))
    let x = min(max(area.minX + margin, area.midX - width / 2), area.maxX - width - margin)
    let y = min(max(area.minY + margin, area.midY - height / 2), area.maxY - height - margin)
    return NSRect(x: x, y: y, width: width, height: height)
}

enum Phase: String {
    case idle, joining, searching, approval, connecting, tunnel, browser
    case disconnected, error, fatal, stopping

    var canPair: Bool { self == .searching || self == .approval || self == .error || self == .disconnected }
    var failed: Bool { self == .error || self == .fatal }
    var symbol: String {
        switch self {
        case .tunnel: return "link.circle.fill"
        case .browser: return "globe"
        case .approval: return "key.fill"
        case .error, .fatal: return "exclamationmark.triangle.fill"
        case .idle: return "link"
        default: return "ellipsis.circle"
        }
    }

    var title: String {
        switch self {
        case .idle: return text("Disconnected", "연결 안 됨")
        case .joining: return text("Joining Wi-Fi…", "Wi-Fi 연결 중…")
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
        case .idle:
            return text("Choose Connect to find your phone.", "연결을 선택하면 휴대전화를 찾습니다.")
        case .searching, .disconnected:
            return detail.isEmpty ? text("On a different network? Scan the Wi-Fi QR code on your phone.", "다른 네트워크에 있다면 휴대전화의 Wi-Fi QR 코드를 스캔하세요.") : detail
        case .joining:
            return text("Checking the Wi-Fi network from your phone.", "휴대전화에서 읽은 Wi-Fi 네트워크를 확인하고 있습니다.")
        case .approval:
            return detail.isEmpty ? text("Match this Mac’s key and IP on your phone before allowing the connection.",
                                         "휴대전화에서 이 Mac의 키와 IP를 대조한 뒤 연결을 허용하세요.") : detail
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
    var expected: String?

    init?(_ bytes: [UInt8]) {
        let parts = String(decoding: bytes, as: UTF8.self)
            .split(separator: "\t", maxSplits: 2, omittingEmptySubsequences: false)
        guard parts.count == 3, parts[0] == "@zrelay" else { return nil }
        if parts[1] == "expected" {
            guard parts[2] == "set" || parts[2] == "clear" else { return nil }
            expected = String(parts[2])
            phase = .joining
            detail = ""
            return
        }
        if parts[1] == "linkstats" {
            guard let row = LinkStats.parse(String(parts[2])) else { return nil }
            stats = row
            phase = .tunnel
            detail = ""
            return
        }
        guard let value = Phase(rawValue: String(parts[1])),
              value != .idle, value != .joining, value != .stopping else { return nil }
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

// One request owns the permission prompt, scan and association. The engine
// must be paused on the confirmed target before we request location access.
@MainActor
private final class WiFiJoinTask: NSObject, @preconcurrency CLLocationManagerDelegate {
    private let cancellation = CheckCancellation()
    private var location: CLLocationManager?
    private var permission: ((Bool) -> Void)?

    func start(_ wifi: WiFiQR, _ done: @escaping (JoinError?) -> Void) {
        let manager = CLLocationManager()
        location = manager
        permission = { [cancellation] granted in
            guard !cancellation.isCancelled else { return }
            guard granted else { done(.location); return }
            DispatchQueue.global(qos: .userInitiated).async {
                let failure: JoinError?
                do { try wifi.associate { cancellation.isCancelled }; failure = nil }
                catch { failure = error as? JoinError ?? .joinFailed }
                DispatchQueue.main.async {
                    if !cancellation.isCancelled { done(failure) }
                }
            }
        }
        manager.delegate = self
        if manager.authorizationStatus == .notDetermined {
            manager.requestWhenInUseAuthorization()
            DispatchQueue.main.asyncAfter(deadline: .now() + 60) { [weak self] in
                self?.resolve(false)
            }
        } else { locationManagerDidChangeAuthorization(manager) }
    }

    func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        guard manager === location, manager.authorizationStatus != .notDetermined else { return }
        resolve(manager.authorizationStatus == .authorizedAlways)
    }

    private func resolve(_ granted: Bool) {
        let callback = permission
        permission = nil
        location?.delegate = nil
        location = nil
        callback?(granted)
    }

    func cancel() {
        cancellation.cancel()
        resolve(false)
    }
}

@MainActor
private final class NotchIndicatorView: NSView {
    var onActivate: (() -> Void)?
    private let phase = NSTextField(labelWithString: "")
    private let metric = NSTextField(labelWithString: "")

    override var isFlipped: Bool { true }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.backgroundColor = NSColor(calibratedWhite: 0.12, alpha: 0.98).cgColor
        layer?.cornerRadius = 12
        layer?.borderWidth = 1
        layer?.borderColor = NSColor.white.withAlphaComponent(0.14).cgColor
        phase.font = .systemFont(ofSize: 12, weight: .semibold)
        phase.textColor = .white
        metric.font = .monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
        metric.textColor = NSColor.white.withAlphaComponent(0.82)
        for field in [phase, metric] {
            field.isBezeled = false
            field.drawsBackground = false
            field.lineBreakMode = .byTruncatingTail
            addSubview(field)
        }
        setAccessibilityElement(true)
        setAccessibilityRole(.button)
        setAccessibilityLabel(text("Open zRelay network status", "zRelay 네트워크 상태 열기"))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ value: StatusReadout) {
        phase.stringValue = value.phase.title
        metric.stringValue = value.warning.isEmpty ? value.bar : value.warning + " " + value.bar
        phase.frame = NSRect(x: 14, y: 8, width: bounds.width - 86, height: 18)
        metric.frame = NSRect(x: bounds.width - 70, y: 8, width: 56, height: 18)
        metric.alignment = .right
        setAccessibilityValue(value.summary)
        toolTip = value.summary
    }

    override func mouseDown(with event: NSEvent) { onActivate?() }
}

@MainActor
private final class NotchIndicatorPanel: NSPanel {
    private let indicator: NotchIndicatorView
    var onActivate: (() -> Void)? {
        didSet { indicator.onActivate = onActivate }
    }

    init() {
        indicator = NotchIndicatorView(frame: NSRect(x: 0, y: 0, width: 184, height: 48))
        super.init(contentRect: indicator.frame, styleMask: [.borderless, .nonactivatingPanel],
                   backing: .buffered, defer: false)
        contentView = indicator
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        level = .statusBar
        collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        hidesOnDeactivate = false
        becomesKeyOnlyIfNeeded = true
        isMovableByWindowBackground = false
        setAccessibilityElement(true)
        setAccessibilityRole(.group)
        setAccessibilityLabel(text("zRelay notch-safe status", "zRelay 노치 안전 상태"))
    }

    func update(_ value: StatusReadout) { indicator.update(value) }

    func reposition(on screen: NSScreen?) {
        guard let screen = screen,
              let frame = notchFallbackFrame(screenFrame: screen.frame, visibleFrame: screen.visibleFrame,
                                             safeAreaInsets: screen.safeAreaInsets, size: frame.size) else {
            orderOut(nil)
            return
        }
        setFrame(frame, display: true)
        orderFrontRegardless()
    }
}

@MainActor
final class RelayApp: NSObject, NSApplicationDelegate {
    private let menu = NSMenu()
    private var item: NSStatusItem?
    private var notchPanel: NotchIndicatorPanel?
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
    private let scanItem = NSMenuItem()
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
    private var scanner: QRScanner?
    private var pendingQR: WiFiQR?
    private var ackDeadline: DispatchWorkItem?
    private var joinTask: WiFiJoinTask?
    private var joinFailed = false
    private var associate: (WiFiJoinTask, WiFiQR, @escaping (JoinError?) -> Void) -> Void = {
        task, wifi, done in task.start(wifi, done)
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        // Keep the menu-bar footprint to one square glyph. A wide status item is
        // the first thing macOS hides around a camera cutout.
        item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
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
        notchPanel = NotchIndicatorPanel()
        notchPanel?.onActivate = { [weak self] in self?.item?.button?.performClick(nil) }
        NotificationCenter.default.addObserver(self, selector: #selector(screenParametersChanged),
                                               name: NSApplication.didChangeScreenParametersNotification, object: nil)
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

    @objc private func screenParametersChanged() { updateNotchPanel() }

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
        add(scanItem, text("Scan Wi-Fi QR code…", "Wi-Fi QR 코드 스캔…"), "qrcode.viewfinder", #selector(scanWiFi))
        add(codeItem, text("Use six-digit code…", "6자리 코드로 확인…"), "key", #selector(pair))
        add(errorItem, text("Show details…", "자세히 보기…"), "info.circle", #selector(showError))
        add(retryItem, text("Retry connection", "연결 다시 시도"), "arrow.clockwise", #selector(retry), key: "r")
        add(connectItem, "", "power", #selector(toggle))
        menu.addItem(.separator())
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
        let needsIP = [Phase.connecting, .browser, .tunnel].contains(phase)
        phoneItem.isHidden = !needsIP || detail.isEmpty
        phoneItem.title = phoneItem.isHidden ? "" : text("Phone · ", "휴대전화 · ") + detail
        updateNetwork()
        connectItem.title = running ? text("Disconnect", "연결 해제") : text("Connect", "연결")
        connectItem.isEnabled = !running || available
        scanItem.isHidden = !available || !phase.canPair
        codeItem.isHidden = scanItem.isHidden || joinFailed
        scanItem.isEnabled = scanner == nil
        codeItem.isEnabled = scanner == nil
        retryItem.isEnabled = available && phase != .joining && scanner == nil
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
        notchPanel?.update(value)
        updateNotchPanel()
        refreshItem.title = snapshot.checking ? text("Checking network…", "네트워크 확인 중…") :
            text("Refresh network and ping", "네트워크 및 ping 새로 고침")
        refreshItem.isEnabled = !snapshot.checking
        chooseItem.title = picker != nil ? text("Reading devices…", "기기 목록 확인 중…") :
            text("Choose a Tailscale device…", "Tailscale 기기 선택…")
        chooseItem.isEnabled = picker == nil
        stopItem.isHidden = !peer.selected
        automaticItem.state = automatic ? .on : .off
    }

    private func updateNotchPanel() {
        guard let panel = notchPanel else { return }
        let screen = item?.button?.window?.screen ?? NSScreen.main ?? NSScreen.screens.first
        panel.reposition(on: screen)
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
            let screen = item?.button?.window?.screen ?? NSScreen.main ?? NSScreen.screens.first
            if let screen = screen {
                window.setFrame(safeDetailFrame(screenFrame: screen.frame, visibleFrame: screen.visibleFrame,
                                                safeAreaInsets: screen.safeAreaInsets, size: content.view.bounds.size),
                                display: false)
            }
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
        if !value.canPair { scanner?.cancel() }
        if value != .error { joinFailed = false }
        if value != .joining {
            joinTask?.cancel()
            joinTask = nil
            pendingQR = nil
            ackDeadline?.cancel()
            ackDeadline = nil
        }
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
        if let acknowledgement = event.expected {
            if phase == .joining, let task = joinTask, let wifi = pendingQR, wifi.acknowledgement == acknowledgement {
                pendingQR = nil
                ackDeadline?.cancel()
                ackDeadline = nil
                associate(task, wifi) { [weak self, weak task] failure in
                    guard let self = self, let task = task, self.joinTask === task,
                          self.worker === process, self.phase == .joining else { return }
                    if let failure = failure {
                        // Keep discovery paused on the scanned phone. The old
                        // Wi-Fi may still lead to a different trusted phone.
                        self.joinFailed = true
                        self.display(.error, failure.message)
                        return
                    }
                    self.display(.searching)
                    self.send("r")
                }
            }
            return
        }
        // The engine may flush the old session before acknowledging the QR.
        if (phase == .joining || joinFailed) && event.phase != .fatal { return }
        if let row = event.stats {
            guard phase == .tunnel else { return }
            link.record(row, at: ProcessInfo.processInfo.systemUptime)
            updateNetwork()
            return
        }
        display(event.phase, event.detail)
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

    @objc private func scanWiFi() {
        guard !asking, scanner == nil, phase.canPair, let process = worker else { return }
        let reader = QRScanner()
        scanner = reader
        refresh()
        reader.scan { [weak self, weak reader] result in
            guard let self = self, let reader = reader, self.scanner === reader else { return }
            self.scanner = nil
            self.refresh()
            guard let result = result, self.worker === process, self.phase.canPair, !self.quitting else { return }
            switch result {
            case let .success(wifi): self.beginJoin(wifi)
            case let .failure(error): self.show(Phase.error.title, error.message, warning: true)
            }
        }
    }

    private func beginJoin(_ wifi: WiFiQR) {
        guard phase.canPair, let process = worker else { return }
        display(.joining)
        let task = WiFiJoinTask()
        joinTask = task
        pendingQR = wifi
        // Only one outstanding expectation per engine. On timeout, terminate
        // that engine before allowing another attempt so a late ack cannot win.
        let deadline = DispatchWorkItem { [weak self, weak task] in
            guard let self = self, let task = task, self.joinTask === task,
                  self.worker === process, self.pendingQR != nil else { return }
            self.disconnect()
            self.show(Phase.error.title, JoinError.timeout.message, warning: true)
        }
        ackDeadline = deadline
        DispatchQueue.main.asyncAfter(deadline: .now() + 15, execute: deadline)
        send(wifi.expectation)
    }

    private func disconnect() {
        guard worker != nil, phase != .stopping, phase != .fatal else { return }
        display(.stopping)
        send("q")
    }

    static func codePrompt(invalid: Bool) -> (NSAlert, NSSecureTextField) {
        let prompt = NSAlert()
        prompt.icon = NSImage(systemSymbolName: "key", accessibilityDescription: nil)
        prompt.messageText = invalid ? text("Enter exactly six digits", "숫자 6자리를 입력하세요") :
            text("Confirm the phone", "휴대전화 확인")
        prompt.informativeText = text(
            "Use the code in zRelay on your phone. It changes every 30 seconds. You still need to approve this Mac on the phone.",
            "휴대전화의 zRelay에 표시된 코드를 입력하세요. 30초마다 바뀝니다. 휴대전화에서 이 Mac을 승인해야 연결됩니다.")
        let field = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 265, height: 26))
        field.placeholderString = text("Six digits", "숫자 6자리")
        field.setAccessibilityLabel(field.placeholderString)
        prompt.accessoryView = field
        prompt.addButton(withTitle: text("Confirm", "확인"))
        prompt.addButton(withTitle: text("Cancel", "취소"))
        prompt.window.initialFirstResponder = field
        return (prompt, field)
    }

    @objc private func pair() {
        guard !asking, scanner == nil, !joinFailed, phase.canPair, let process = worker else { return }
        asking = true
        defer { asking = false }
        var invalid = false
        while worker === process && phase.canPair {
            let (prompt, field) = Self.codePrompt(invalid: invalid)
            NSApp.activate(ignoringOtherApps: true)
            let result = prompt.runModal()
            defer { field.stringValue = "" }
            guard result == .alertFirstButtonReturn, worker === process, phase.canPair else { return }
            invalid = !submitCode(field.stringValue)
            if !invalid { return }
        }
    }

    private func submitCode(_ value: String) -> Bool {
        guard phase.canPair, !joinFailed, let code = pairingCode(value) else { return false }
        display(.searching)
        send("code " + code)
        return true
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
        scanner?.cancel()
        monitor.stop()
        picker?.cancel()
        peers.stop()
        cancelCheck()
        guard worker != nil else { return .terminateNow }
        disconnect()
        return .terminateLater
    }

    #if NETWORK_FIXTURES
    func connectionMenu(search: String, failure: JoinError?) -> NSMenu {
        setupMenu()
        worker = Process()
        joinFailed = failure != nil
        display(failure == nil ? .searching : .error, failure?.message ?? search)
        return menu
    }
    #endif

    // Exercise actual menu controls on the Mac runner without starting a tunnel.
    func selfTest() {
        let screen = NSRect(x: 0, y: 0, width: 1512, height: 982)
        let visible = NSRect(x: 0, y: 0, width: 1512, height: 950)
        let notch = notchFallbackFrame(screenFrame: screen, visibleFrame: visible,
                                       safeAreaInsets: NSEdgeInsets(top: 37, left: 0, bottom: 0, right: 0))
        precondition(notch != nil && notch!.maxY <= visible.maxY && notch!.minY >= 0,
                     "Notch fallback must stay within the safe visible frame")
        precondition(notchFallbackFrame(screenFrame: screen, visibleFrame: visible,
                                       safeAreaInsets: NSEdgeInsets(top: 0, left: 0, bottom: 0, right: 0)) == nil,
                     "Non-notch screens must not get a floating fallback")
        let detailFrame = safeDetailFrame(screenFrame: screen, visibleFrame: visible,
                                          safeAreaInsets: NSEdgeInsets(top: 37, left: 0, bottom: 0, right: 0))
        precondition(detailFrame.maxY <= visible.maxY && detailFrame.minY >= 37,
                     "Details window must stay below the notch safe area")
        setupMenu()
        refresh()
        precondition(modeItem.state == .off && modeItem.isEnabled && !checkItem.isEnabled)
        toggleMode()
        precondition(modeItem.state == .on)
        worker = Process()
        let pipe = Pipe()
        input = pipe.fileHandleForWriting
        for phase in [Phase.searching, .approval, .error] {
            display(phase, "Phone identity changed. Verify Mac 12CD-3456-78EF · 192.168.49.212 on your phone.")
            precondition(!codeItem.isHidden && !scanItem.isHidden && retryItem.isEnabled && !modeItem.isEnabled,
                         "Recovery and fallback must remain available")
            let labels = panel.view.subviews.compactMap { $0 as? NSTextField }
            precondition(labels.contains { !$0.isHidden && $0.stringValue == text("Phone RTT", "휴대전화 왕복 시간") },
                         "Keep existing ping status visible while waiting for approval")
            guard let label = labels.first(where: { $0.stringValue == detail }) else {
                preconditionFailure("Details must be visible in the menu")
            }
            precondition(label.cell!.cellSize(forBounds: label.bounds).height <= label.bounds.height && label.maximumNumberOfLines != 1 && label.lineBreakMode == .byWordWrapping, "Details must wrap")
        }
        precondition(!submitCode("00000") && submitCode("001234"))
        let pin = String(repeating: "ABCD0123", count: 8)
        let sample = WiFiQR("WIFI:T:WPA;S:Android AP;P:01234567;Z:\(pin);;")!
        var joins = 0
        associate = { _, wifi, done in
            precondition(wifi.ssid == "Android AP")
            joins += 1
            done(nil)
        }
        beginJoin(sample)
        precondition(phase == .joining && joins == 0 && !retryItem.isEnabled, "Wait for engine before association")
        handle(Event(Array("@zrelay\texpected\tclear".utf8))!, from: worker!)
        precondition(joins == 0, "Reject a stale acknowledgement")
        handle(Event(Array("@zrelay\texpected\tset".utf8))!, from: worker!)
        handle(Event(Array("@zrelay\texpected\tset".utf8))!, from: worker!)
        precondition(joins == 1 && phase == .searching, "Only join once, then resume discovery")
        // The previous network may still have a different approved phone.
        // Only the matching join may resume discovery, and only on success.
        var callback: ((JoinError?) -> Void)?
        associate = { _, _, done in callback = done }
        let ack = Event(Array("@zrelay\texpected\tset".utf8))!
        let secondPin = String(repeating: "56789ABC", count: 8)
        let second = WiFiQR("WIFI:T:WPA;S:Other AP;P:01234567;Z:\(secondPin);;")!
        beginJoin(sample)
        handle(ack, from: worker!)
        let previous = callback!
        previous(nil)
        beginJoin(second)
        handle(ack, from: worker!)
        previous(nil)
        precondition(phase == .joining, "A stale Wi-Fi completion resumed the next request")
        callback?(.joinFailed)
        precondition(phase == .error && detail == JoinError.joinFailed.message && retryItem.isEnabled &&
                     !scanItem.isHidden && codeItem.isHidden && !submitCode("001234"),
                     "Unverified Wi-Fi must require a user decision")
        handle(Event(Array("@zrelay\tapproval\told".utf8))!, from: worker!)
        precondition(phase == .error, "Ignore events queued for the old network")
        retry()
        precondition(phase == .searching)
        beginJoin(second)
        handle(ack, from: worker!)
        callback?(.location)
        precondition(phase == .error && detail == JoinError.location.message && !scanItem.isHidden)
        beginJoin(second)
        handle(ack, from: worker!)
        callback?(nil)
        precondition(phase == .searching)
        display(.browser)
        precondition(!checkItem.isEnabled && codeItem.isHidden && scanItem.isHidden && !submitCode("001234"))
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
        precondition(pipe.fileHandleForReading.readDataToEndOfFile() == Data(("code 001234\nexpect \(pin)\nr\n" +
            "expect \(pin)\nr\nexpect \(secondPin)\nr\nexpect \(secondPin)\nexpect \(secondPin)\nr\nr\nq\n").utf8))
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
    precondition(pairingCode("012345") == "012345", "Must keep the leading zero of a short code")
    for invalid in ["", "12345", "1234567", "１２３４５６", " 123456", "12-3456", "123456\nq", "0123-4567-89ab"] {
        precondition(pairingCode(invalid) == nil, "Reject invalid code")
    }
    precondition(connectArguments(primary: false) == ["-ui", "-lang", language])
    precondition(connectArguments(primary: true).last == "-mac-primary")
    var stream = Stream()
    precondition(stream.read(Data("@zrelay\texpected\tset\n@zrelay\texpected\tclear\n".utf8)).count == 2,
                 "Recognize target acknowledgements")
    precondition(stream.read(Data("@zrelay\texpected\tother\n".utf8)).isEmpty)
    let data = Data("other\n@zrelay\tfake\t\n@zrelay\tapproval\t\n@zrelay\terror\t연결 실패\n".utf8)
    let events = data.flatMap { stream.read(Data([$0])) }
    precondition(events.count == 2 && events.first?.phase == .approval && events.last?.detail == "연결 실패")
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
        checkWiFiQR()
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
