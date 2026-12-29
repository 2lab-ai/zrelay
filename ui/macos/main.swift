import AppKit
import CoreLocation
import Darwin

// The options are for the self-test and the offline renders.
let korean = CommandLine.arguments.contains("--ko") ||
    !CommandLine.arguments.contains("--en") && Locale.preferredLanguages.first?.hasPrefix("ko") == true
let language = korean ? "ko" : "en"
func text(_ en: String, _ ko: String) -> String { korean ? ko : en }

// Tailscale follows the interface that owns the IPv4 default route, so Connect
// is always asked for it. The link status reports what it could set up.
func connectArguments() -> [String] { ["-ui", "-lang", language, "-mac-primary"] }

// Homebrew keeps each version in a folder of its own and deletes the old one
// even while it runs. Its link to the installed version stays.
func installedVersion(of app: String) -> String? {
    let parts = app.components(separatedBy: "/Cellar/")
    guard parts.count == 2 else { return nil }
    var rest = parts[1].components(separatedBy: "/")
    guard rest.count > 2 else { return nil }
    rest.remove(at: 1)
    return parts[0] + "/opt/" + rest.joined(separator: "/")
}

// Of two apps exactly one is older, also if both start at once.
func startedBefore(_ a: (Date?, pid_t), _ b: (Date?, pid_t)) -> Bool {
    let first = a.0 ?? .distantPast, second = b.0 ?? .distantPast
    return first != second ? first < second : a.1 < b.1
}

// Never send arbitrary field contents to the command stream.
func pairingCode(_ input: String) -> String? {
    guard input.utf8.count == 6, input.utf8.allSatisfy({ (48...57).contains($0) }) else { return nil }
    return input
}

// Keep windows below the menu bar and outside the camera housing.
func safeVisibleFrame(screenFrame: NSRect, visibleFrame: NSRect, safeAreaInsets: NSEdgeInsets) -> NSRect {
    let safe = NSRect(x: screenFrame.minX + safeAreaInsets.left,
                      y: screenFrame.minY + safeAreaInsets.bottom,
                      width: max(0, screenFrame.width - safeAreaInsets.left - safeAreaInsets.right),
                      height: max(0, screenFrame.height - safeAreaInsets.top - safeAreaInsets.bottom))
    return safe.intersection(visibleFrame)
}

func safeDetailFrame(screenFrame: NSRect, visibleFrame: NSRect, safeAreaInsets: NSEdgeInsets,
                     size: NSSize = NSSize(width: 500, height: 690), margin: CGFloat = 16) -> NSRect {
    let area = safeVisibleFrame(screenFrame: screenFrame, visibleFrame: visibleFrame,
                                safeAreaInsets: safeAreaInsets)
    guard !area.isNull else { return NSRect(origin: .zero, size: size) }
    let width = min(size.width, max(1, area.width - margin * 2))
    let height = min(size.height, max(1, area.height - margin * 2))
    let x = min(max(area.minX + margin, area.midX - width / 2), area.maxX - width - margin)
    let y = min(max(area.minY + margin, area.midY - height / 2), area.maxY - height - margin)
    return NSRect(x: x, y: y, width: width, height: height)
}

// Everything the app can observe about its menu bar item. macOS can host the
// item in another process, so no single field proves where the item is.
struct BarSight {
    var item: NSRect?
    var unoccluded: Bool?   // the item's own window says that it can be seen
    var listed: Bool?       // the window server shows an item at the same place
    var menuBar: Bool?      // this screen shows its menu bar now
    var screen = NSRect.zero
    var safeTop: CGFloat = 0
    var left: NSRect?
    var right: NSRect?

    // The camera housing fills the gap between the two menu bar areas.
    var housing: NSRect? {
        guard safeTop > 0, let left = left, let right = right, right.minX - left.maxX > 1 else { return nil }
        return NSRect(x: left.maxX, y: screen.maxY - safeTop, width: right.minX - left.maxX, height: safeTop)
    }
}

enum BarPlacement {
    case full     // glyph and number
    case glyph    // no room for the number
    case pill     // no room for the glyph either
    case nothing  // no agreement between the signals: leave the item as it is
}

// known: the item was visible before, so its signals work on this Mac.
// failedEdge: the number came back at this right edge once and did not fit.
func barPlacement(_ sight: BarSight, compact: Bool, fullWidth: CGFloat, known: Bool = false,
                  failedEdge: CGFloat? = nil) -> BarPlacement {
    guard let item = sight.item, item.width > 0, item.height > 0, sight.screen.width > 0 else { return .nothing }
    // Without a housing nothing is in the way, whatever the other signals say.
    guard let housing = sight.housing else { return .full }
    // Both signals have to agree. The place along the menu bar does not matter:
    // macOS moves an item under the housing, below the app menus or past the
    // screen edge. In the free area or off that row, silent signals can also
    // mean that they do not work here, unless they worked before.
    if sight.listed == false && sight.unoccluded == false {
        let row = sight.screen.maxY - max(sight.safeTop, 24)...sight.screen.maxY
        guard sight.menuBar == true, known || (row.contains(item.midY) && item.minX < housing.maxX) else { return .nothing }
        return compact ? .pill : .glyph
    }
    guard sight.listed == true || sight.unoccluded == true, item.minX >= housing.maxX - 1 else { return .nothing }
    // Items grow to the left. Ask for spare room before the number returns,
    // so that the item does not switch back and forth at the limit.
    let edge = max(housing.maxX + 12 + fullWidth, (failedEdge ?? -.infinity) + 12)
    return !compact || item.maxX >= edge ? .full : .glyph
}

// Act only on a result that stays the same for two checks about a second
// apart. Other updates in between do not even look.
struct BarPlacer {
    private(set) var placement = BarPlacement.nothing
    private(set) var compact = false
    private var candidate = BarPlacement.nothing
    private var checked = -TimeInterval.infinity
    private var known = false
    private var settled = 0
    private var returnedAt: CGFloat?
    private var failedEdge: CGFloat?

    // Returns what it saw, or nil if it is too early to look again.
    @discardableResult
    mutating func check(at now: TimeInterval, fullWidth: CGFloat, _ look: () -> BarSight) -> BarSight? {
        guard now - checked >= 0.8 else { return nil }
        checked = now
        let sight = look()
        let next = barPlacement(sight, compact: compact, fullWidth: fullWidth, known: known, failedEdge: failedEdge)
        known = known || sight.listed == true || sight.unoccluded == true
        defer { candidate = next }
        // After five good checks the returned number has its place.
        settled = next == .full && placement == .full ? settled + 1 : 0
        if settled == 5 { returnedAt = nil }
        guard next == candidate, next != placement else { return sight }
        placement = next
        if sight.housing == nil {
            (returnedAt, failedEdge) = (nil, nil)
        } else if next == .full && compact {
            returnedAt = sight.item?.maxX
        } else if next == .glyph && !compact {
            // The number came back here and the item disappeared again.
            (returnedAt, failedEdge) = (nil, returnedAt ?? failedEdge)
        }
        if next != .nothing { compact = next != .full }
        return sight
    }
}

// The screen an item belongs to, even after it moved past a side edge.
func screenIndex(for item: NSRect, in screens: [NSRect]) -> Int? {
    screens.indices.filter { screens[$0].minY <= item.midY && item.midY <= screens[$0].maxY }.min {
        func gap(_ screen: NSRect) -> CGFloat { max(0, screen.minX - item.midX, item.midX - screen.maxX) }
        return gap(screens[$0]) < gap(screens[$1])
    }
}

func pillFrame(housing: NSRect, content: CGFloat) -> NSRect {
    let width = min(housing.width, content + 24), height: CGFloat = 24
    return NSRect(x: housing.midX - width / 2, y: housing.minY - height - 3, width: width, height: height)
}

enum Phase: String {
    case idle, joining, searching, approval, connecting, tunnel
    case disconnected, error, fatal, stopping

    var canPair: Bool { self == .searching || self == .approval || self == .error || self == .disconnected }
}

// What this Connect process has been through. It decides whether the user has
// anything to do and whether macOS is about to ask for a password.
struct Session {
    enum Prompt { case expected, possible, unneeded }
    private var phase = Phase.idle
    private var asked = false
    private var connected = false
    private var approving = false
    private var lost = false

    // Set while a connection that worked is being restored.
    var recovering: Bool { connected && lost }

    mutating func enter(_ next: Phase) {
        if phase == .connecting && next != .connecting { asked = true }
        phase = next
        switch next {
        case .disconnected: lost = true
        case .tunnel:
            asked = true
            connected = true
            approving = false
            lost = false
        case .joining, .error:
            // Another phone, or a problem only the user can solve.
            connected = false
            lost = false
        case .idle, .stopping, .fatal: self = Session()
        // The phone may be another one, and that one needs a new prompt.
        case .approval: approving = true
        case .searching, .connecting: break
        }
    }

    // Retry during a tunnel ends it for a moment and keeps the approval.
    mutating func retry() {
        if phase == .tunnel { lost = true }
    }

    var prompt: Prompt { recovering && !approving ? .unneeded : asked ? .possible : .expected }
}

// The socket of the network helper that the first administrator prompt
// installed. The name follows serviceSocket in desktop/service.go.
func helperInstalled() -> Bool {
    var info = stat()
    return lstat("/var/run/ai.twolab.zrelay.network.\(getuid()).v1.sock", &info) == 0 && info.st_mode & S_IFMT == S_IFSOCK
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

// The menu bar item's content in a capsule below the camera housing.
@MainActor
final class PillView: NSView {
    var onPress: (() -> Void)?
    private var content = BarContent.quiet

    override init(frame: NSRect) {
        super.init(frame: frame)
        setAccessibilityElement(true)
        setAccessibilityRole(.button)
        setAccessibilityLabel(text("Open the zRelay menu", "zRelay 메뉴 열기"))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    func update(_ value: StatusReadout) {
        content = value.bar
        setAccessibilityValue(value.summary)
        toolTip = value.summary
        needsDisplay = true
    }

    override func draw(_ rect: NSRect) {
        let shape = NSBezierPath(roundedRect: bounds.insetBy(dx: 0.5, dy: 0.5), xRadius: bounds.height / 2, yRadius: bounds.height / 2)
        NSColor.windowBackgroundColor.setFill()
        shape.fill()
        NSColor.separatorColor.setStroke()
        shape.stroke()
        guard let context = NSGraphicsContext.current?.cgContext else { return }
        let image = BarArt.image(content)
        let frame = NSRect(x: (bounds.width - BarArt.contentWidth(content)) / 2, y: (bounds.height - image.size.height) / 2,
                           width: image.size.width, height: image.size.height)
        context.beginTransparencyLayer(auxiliaryInfo: nil)
        image.draw(in: frame)
        NSColor.labelColor.setFill()
        frame.fill(using: .sourceIn)
        context.endTransparencyLayer()
    }

    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
    override func mouseDown(with event: NSEvent) { onPress?() }
    override func accessibilityPerformPress() -> Bool { onPress?(); return onPress != nil }
}

@MainActor
private final class PillPanel: NSPanel {
    let pill = PillView(frame: .zero)

    init() {
        super.init(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
        contentView = pill
        isOpaque = false
        backgroundColor = .clear
        hasShadow = true
        level = .statusBar
        collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle, .fullScreenNone]
        hidesOnDeactivate = false
        becomesKeyOnlyIfNeeded = true
    }
}

@MainActor
final class RelayApp: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private let menu = NSMenu()
    private var item: NSStatusItem?
    private var pillPanel: PillPanel?
    private var placer = BarPlacer()
    private var barWidth = BarArt.fullWidth + 16
    private let monitor = NetworkMonitor()
    private let peers = PeerMonitor()
    private let panel = NetworkPanel()
    private var details: NetworkPanel?
    private var detailsWindow: NSWindow?
    private var snapshot = NetworkSnapshot()
    private var peer = PeerReadout()
    private var link = LinkHistory()
    private var barSight = BarSight()
    private let refreshItem = NSMenuItem()
    private let chooseItem = NSMenuItem()
    private let stopItem = NSMenuItem()
    private let automaticItem = NSMenuItem()
    private var automatic = false
    private var picker: CheckCancellation?
    private let detailsItem = NSMenuItem()
    private let tailscaleItem = NSMenuItem()
    private let pillItem = NSMenuItem()
    // The first group follows the state, with the most useful action on top.
    private var stateItems: [NSMenuItem] = []
    private let connectItem = NSMenuItem()
    private let codeItem = NSMenuItem()
    private let scanItem = NSMenuItem()
    private let retryItem = NSMenuItem()
    private let checkItem = NSMenuItem()
    private var phase = Phase.idle
    private var detail = ""
    private var session = Session()
    var pillChoice: (load: () -> Bool, save: (Bool) -> Void) = (
        { UserDefaults.standard.object(forKey: "pillBelowHousing") as? Bool ?? true },
        { UserDefaults.standard.set($0, forKey: "pillBelowHousing") })
    var installed: () -> Bool = helperInstalled
    var presentDetails: (RelayApp) -> Void = { $0.openDetails() }
    private var worker: Process?
    private var input: FileHandle?
    private var diagnostic: CheckCancellation?
    private var quitting = false
    private var moving = false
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
            self?.watchBar()
        }
        monitor.onReset = { [weak self] sleeping in
            guard let self = self else { return }
            self.link = LinkHistory(startedAt: ProcessInfo.processInfo.systemUptime)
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
        endOlder { [weak self] in
            guard let self = self, self.worker == nil, !self.quitting else { return }
            self.toggle()
        }
    }

    // An update does not end the version that runs. Two of them would compete
    // for the phone, so nothing connects by itself before the older one is gone.
    private func endOlder(asked: Bool = false, then start: @escaping () -> Void) {
        let own = NSRunningApplication.current
        let older = NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier ?? "")
            .filter { !$0.isTerminated && startedBefore(($0.launchDate, $0.processIdentifier), (own.launchDate, own.processIdentifier)) }
        guard !older.isEmpty else { start(); return }
        if !asked { older.forEach { $0.terminate() } }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in self?.endOlder(asked: true, then: start) }
    }

    // Opening the app again always leads somewhere visible, even if macOS has
    // no room for the menu bar item.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !openInstalledVersion() { presentDetails(self) }
        return true
    }

    private func setupMenu() {
        peers.onChange = { [weak self] sample in
            self?.peer = PeerReadout(sample)
            self?.updateNetwork()
        }
        menu.autoenablesItems = false
        menu.delegate = self
        let header = NSMenuItem()
        header.view = panel.view
        menu.addItem(header)
        menu.addItem(.separator())

        let tailscale = NSMenu()
        tailscale.autoenablesItems = false
        func add(_ row: NSMenuItem, _ name: String, _ action: Selector?, key: String = "", to menu: NSMenu? = nil) {
            row.title = name
            row.target = self
            row.action = action
            row.keyEquivalent = key
            (menu ?? self.menu).addItem(row)
        }
        add(scanItem, text("Scan Wi-Fi QR code…", "Wi-Fi QR 코드 스캔…"), #selector(scanWiFi))
        add(codeItem, text("Use six-digit code…", "6자리 코드로 확인…"), #selector(pair))
        add(retryItem, text("Retry", "다시 시도"), #selector(retry), key: "r")
        add(connectItem, "", #selector(toggle))
        stateItems = [scanItem, codeItem, retryItem, connectItem]
        menu.addItem(.separator())
        add(detailsItem, text("Network details…", "네트워크 상세 정보…"), #selector(showNetwork), key: "i")
        add(refreshItem, text("Refresh network and ping", "네트워크 및 ping 새로 고침"), #selector(refreshNetwork))
        refreshItem.toolTip = text("Contacts Google and Cloudflare. This may use mobile data.",
                                   "Google과 Cloudflare에 요청을 보냅니다. 모바일 데이터를 사용할 수 있습니다.")
        add(automaticItem, text("Automatic HTTPS checks", "HTTPS 자동 확인"), #selector(toggleAutomatic))
        automaticItem.toolTip = text("Contacts Google and Cloudflare every 30 seconds. This may use mobile data.",
                                     "30초마다 Google과 Cloudflare에 요청을 보냅니다. 모바일 데이터를 사용할 수 있습니다.")
        add(tailscaleItem, "Tailscale", nil)
        tailscaleItem.submenu = tailscale
        add(chooseItem, text("Choose device…", "기기 선택…"), #selector(choosePeer), to: tailscale)
        add(stopItem, text("Stop ping", "ping 중지"), #selector(stopPeer), to: tailscale)
        add(checkItem, text("Check control path…", "제어 경로 검사…"), #selector(check), to: tailscale)
        menu.addItem(.separator())
        add(pillItem, text("Show below the camera if hidden", "카메라에 가리면 아래에 표시"), #selector(togglePill))
        pillItem.toolTip = text("If the camera housing hides the menu bar item, show it in a small capsule below the housing.",
                                "카메라 영역이 메뉴 막대 항목을 가리면 바로 아래에 작게 표시합니다.")
        add(NSMenuItem(), text("Quit zRelay", "zRelay 종료"), #selector(quit), key: "q")
    }

    func menuWillOpen(_ menu: NSMenu) { panel.menuOpen = true }

    func menuDidClose(_ menu: NSMenu) {
        panel.menuOpen = false
        refresh()
    }

    private var available: Bool { worker != nil && phase != .stopping && phase != .fatal }

    private var stateOrder: [NSMenuItem] {
        if phase == .tunnel { return (readout.suggestsRetry ? [retryItem, connectItem] : [connectItem, retryItem]) + [scanItem, codeItem] }
        return joinFailed ? [scanItem, codeItem, retryItem, connectItem] : [retryItem, scanItem, codeItem, connectItem]
    }

    // Nothing to try again while Connect looks for the phone the first time
    // or waits for the first answer.
    private var canRetry: Bool {
        available && phase != .joining && (session.recovering || [.tunnel, .disconnected, .error].contains(phase) ||
            phase == .searching && !detail.isEmpty)
    }

    // Rows do not move under the pointer while the menu is open. One that no
    // longer applies stops working and goes away later.
    private func show(_ row: NSMenuItem, if applies: Bool, enabled: Bool = true) {
        if !panel.menuOpen { row.isHidden = !applies }
        row.isEnabled = applies && enabled
    }

    private func arrange() {
        let wanted = stateOrder
        guard !panel.menuOpen, wanted != stateItems, let top = menu.items.firstIndex(where: { stateItems.contains($0) }) else { return }
        stateItems.forEach(menu.removeItem)
        for (offset, row) in wanted.enumerated() { menu.insertItem(row, at: top + offset) }
        stateItems = wanted
    }

    private func refresh() {
        let running = worker != nil
        connectItem.title = !running ? text("Connect", "연결") : phase == .tunnel || phase == .stopping ?
            text("Disconnect", "연결 해제") : text("Cancel", "취소")
        connectItem.isEnabled = !running || available
        let pairs = available && phase.canPair
        show(scanItem, if: pairs, enabled: scanner == nil)
        // The code confirms a phone for the first time. It has no use while
        // the same phone is being found again.
        show(codeItem, if: pairs && !joinFailed && (!session.recovering || phase == .approval), enabled: scanner == nil)
        show(retryItem, if: canRetry, enabled: scanner == nil)
        updateNetwork()
    }

    #if NETWORK_FIXTURES
    private var shown: StatusReadout?
    #endif

    private var readout: StatusReadout {
        #if NETWORK_FIXTURES
        if let shown = shown { return shown }
        #endif
        let now = ProcessInfo.processInfo.systemUptime
        return StatusReadout(phase: phase, detail: detail, network: snapshot, history: link, silence: link.silence(at: now), peer: peer,
                             recovering: session.recovering, prompt: installed() ? .unneeded : session.prompt)
    }

    private func updateNetwork() {
        link.expire(at: ProcessInfo.processInfo.systemUptime)
        let value = readout
        panel.update(value)
        arrange()
        // Keep the details view current even while it is hidden, so that a
        // stopped device or a closed tunnel never reappears.
        details?.update(value)
        fitDetails()
        offerPrimary(details)
        if let button = item?.button {
            button.image = BarArt.image(value.bar, compact: placer.compact)
            button.toolTip = value.summary
            button.setAccessibilityLabel(value.summary)
        }
        pillPanel?.pill.update(value)
        show(refreshItem, if: phase == .tunnel, enabled: !snapshot.checkingInternet)
        show(tailscaleItem, if: snapshot.tailscale != .missing)
        chooseItem.isEnabled = picker == nil
        stopItem.isHidden = !peer.selected
        checkItem.isHidden = phase != .tunnel || value.history.latest?.primary != true
        checkItem.isEnabled = diagnostic == nil
        automaticItem.state = automatic ? .on : .off
        pillItem.state = pillChoice.load() ? .on : .off
        // The capsule and its switch are only for a Mac that hides the item.
        show(pillItem, if: placer.placement == .pill || !pillChoice.load())
    }

    private var primaryItem: NSMenuItem? { phase == .tunnel ? retryItem : stateOrder.first { !$0.isHidden } }

    // The window offers the first action of the menu. Approval happens on the
    // phone, so there is nothing to press here. While connected the buttons
    // keep their places and only the emphasis follows the state.
    private func offerPrimary(_ window: NetworkPanel?) {
        let main = primaryItem, ready = phase == .tunnel
        window?.setPrimary(phase == .approval ? nil : main?.title, enabled: main?.isEnabled == true,
                           isDefault: ready ? readout.suggestsRetry : main !== connectItem || worker == nil,
                           disconnects: ready)
    }

    private func pressPrimary() {
        guard let row = primaryItem, row.isEnabled, let action = row.action else { return }
        NSApp.sendAction(action, to: self, from: row)
    }

    // MARK: menu bar visibility

    // Only this check may change the placement.
    private func watchBar() {
        let compact = placer.compact
        guard let sight = placer.check(at: ProcessInfo.processInfo.systemUptime, fullWidth: barWidth, {
            Self.sight(of: item?.button?.window)
        }) else { return }
        barSight = sight
        // macOS adds its own padding around the image.
        if !compact, let width = sight.item?.width, width < 160 { barWidth = max(barWidth, width) }
        if placer.compact != compact { updateNetwork() }
        placePill(sight)
    }

    private func placePill(_ sight: BarSight) {
        guard placer.placement == .pill, pillChoice.load(), let housing = sight.housing else {
            pillPanel?.orderOut(nil)
            return
        }
        let panel = pillPanel ?? PillPanel()
        pillPanel = panel
        panel.pill.onPress = { [weak self, weak panel] in
            guard let self = self, let pill = panel?.pill else { return }
            self.menu.popUp(positioning: nil, at: NSPoint(x: 0, y: -4), in: pill)
        }
        let value = readout
        panel.pill.update(value)
        panel.setFrame(pillFrame(housing: housing, content: BarArt.contentWidth(value.bar)), display: true)
        panel.orderFrontRegardless()
    }

    private static func sight(of window: NSWindow?) -> BarSight {
        var sight = BarSight()
        let screens = NSScreen.screens
        guard let window = window, let screen = window.screen ??
            screenIndex(for: window.frame, in: screens.map { $0.frame }).map({ screens[$0] }) ?? screens.first else { return sight }
        sight.item = window.frame
        sight.unoccluded = window.occlusionState.contains(.visible)
        sight.screen = screen.frame
        sight.safeTop = screen.safeAreaInsets.top
        sight.left = screen.auxiliaryTopLeftArea
        sight.right = screen.auxiliaryTopRightArea
        guard sight.housing != nil, let main = screens.first,
              let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as? [[String: Any]] else { return sight }
        // Window positions and levels only. Names and contents are not read.
        func frames(_ level: CGWindowLevelKey) -> [NSRect] {
            list.compactMap { row in
                guard row[kCGWindowLayer as String] as? Int == Int(CGWindowLevelForKey(level)),
                      let bounds = row[kCGWindowBounds as String] as? NSDictionary,
                      let rect = CGRect(dictionaryRepresentation: bounds) else { return nil }
                return NSRect(x: rect.minX, y: main.frame.maxY - rect.maxY, width: rect.width, height: rect.height)
            }
        }
        sight.menuBar = frames(.mainMenuWindow).contains { abs($0.minX - screen.frame.minX) < 1 && abs($0.width - screen.frame.width) < 1 &&
            abs($0.maxY - screen.frame.maxY) < 2 }
        let items = frames(.statusWindow).filter { abs($0.maxY - screen.frame.maxY) < 8 && $0.intersects(screen.frame) }
        // An empty list says nothing about this item.
        sight.listed = items.isEmpty ? nil : items.contains {
            abs($0.midX - window.frame.midX) < 8 && abs($0.width - window.frame.width) < 24
        }
        return sight
    }

    @objc private func togglePill() {
        pillChoice.save(!pillChoice.load())
        updateNetwork()
        placePill(barSight)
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

    @objc private func showNetwork() { presentDetails(self) }

    // The window grows with its content and keeps its top edge in place. It
    // gives back height when it opens again, so that a lost connection does
    // not move the buttons.
    private func fitDetails() {
        guard let window = detailsWindow, let content = details, let screen = window.screen ?? NSScreen.main else { return }
        let area = safeVisibleFrame(screenFrame: screen.frame, visibleFrame: screen.visibleFrame, safeAreaInsets: screen.safeAreaInsets)
        let wanted = window.frameRect(forContentRect: NSRect(origin: .zero, size: content.fittingSize)).height
        let height = min(wanted, area.height - 32)
        let change = height - window.frame.height
        guard height > 0, change > 1 || (change < -1 && !window.isVisible) else { return }
        let bottom = max(area.minY + 16, window.frame.maxY - height)
        window.setFrame(NSRect(x: window.frame.minX, y: bottom, width: window.frame.width, height: height), display: true)
    }

    private func openDetails() {
        if detailsWindow == nil {
            let content = NetworkPanel(detail: true)
            content.update(readout)
            content.view.setFrameSize(content.fittingSize)
            content.onRefresh = { [weak self] in self?.refreshNetwork() }
            content.onPrimary = { [weak self] in self?.pressPrimary() }
            content.onDisconnect = { [weak self] in self?.disconnect() }
            content.onMenu = { [weak self] button in
                self?.menu.popUp(positioning: nil, at: NSPoint(x: 0, y: button.bounds.maxY + 4), in: button)
            }
            let window = NSWindow(contentRect: content.view.bounds, styleMask: [.titled, .closable, .miniaturizable],
                                  backing: .buffered, defer: false)
            window.title = text("zRelay network details", "zRelay 네트워크 상세 정보")
            window.isReleasedWhenClosed = false
            window.contentView = content.view
            let screen = item?.button?.window?.screen ?? NSScreen.main ?? NSScreen.screens.first
            if let screen = screen {
                let size = window.frameRect(forContentRect: content.view.bounds).size
                window.setFrame(safeDetailFrame(screenFrame: screen.frame, visibleFrame: screen.visibleFrame,
                                                safeAreaInsets: screen.safeAreaInsets, size: size),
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

    static func peerPrompt(_ choices: [PeerChoice]) -> (NSAlert, NSPopUpButton, NSTextField) {
        let prompt = NSAlert()
        prompt.messageText = text("Ping a Tailscale device", "Tailscale 기기 ping")
        let box = NSView(frame: NSRect(x: 0, y: 0, width: 320, height: 67))
        let list = NSPopUpButton(frame: NSRect(x: 0, y: 35, width: 320, height: 28), pullsDown: false)
        list.setAccessibilityLabel(text("Tailscale device", "Tailscale 기기"))
        for choice in choices {
            let row = NSMenuItem(title: choice.name, action: nil, keyEquivalent: "")
            row.toolTip = choice.ip
            list.menu?.addItem(row)
        }
        if choices.isEmpty {
            list.addItem(withTitle: text("No devices found", "기기를 찾지 못함"))
            list.isEnabled = false
        }
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        field.placeholderString = text("Or a Tailscale IP, 100.x.x.x", "또는 Tailscale IP, 100.x.x.x")
        field.setAccessibilityLabel(text("Tailscale IPv4 address", "Tailscale IPv4 주소"))
        box.addSubview(list)
        box.addSubview(field)
        prompt.accessoryView = box
        prompt.addButton(withTitle: text("Start ping", "ping 시작"))
        prompt.addButton(withTitle: text("Cancel", "취소"))
        prompt.window.initialFirstResponder = choices.isEmpty ? field : list
        return (prompt, list, field)
    }

    private func promptForPeer(_ choices: [PeerChoice]) {
        let (prompt, list, field) = Self.peerPrompt(choices)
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
            if value == .tunnel || phase == .tunnel { monitor.networkChanged() }
            link = LinkHistory(startedAt: ProcessInfo.processInfo.systemUptime)
        }
        session.enter(value)
        phase = value
        detail = message
        refresh()
    }

    private var connectURL: URL { Bundle.main.bundleURL.appendingPathComponent("Contents/Resources/zRelay-Connect") }
    private var complete: Bool { FileManager.default.isExecutableFile(atPath: connectURL.path) }

    // After an update this app is gone from the disk and can only make room for
    // the new one, which connects by itself.
    private func openInstalledVersion() -> Bool {
        guard !moving else { return true }
        guard worker == nil, !complete, let path = installedVersion(of: Bundle.main.bundlePath),
              FileManager.default.fileExists(atPath: path) else { return false }
        moving = true
        let options = NSWorkspace.OpenConfiguration()
        options.createsNewApplicationInstance = true
        let app = URL(fileURLWithPath: path).resolvingSymlinksInPath()
        NSWorkspace.shared.openApplication(at: app, configuration: options) { [weak self] _, failure in
            DispatchQueue.main.async {
                guard let self = self else { return }
                self.moving = false
                guard let failure = failure else { NSApp.terminate(nil); return }
                self.display(.fatal, failure.localizedDescription)
                self.showError()
            }
        }
        return true
    }

    @objc private func toggle() {
        guard worker == nil else { disconnect(); return }
        guard !openInstalledVersion() else { return }
        let process = Process()
        let upstream = Pipe()
        let downstream = Pipe()
        process.executableURL = connectURL
        guard complete else {
            display(.fatal, text("zRelay was moved or deleted. Quit it, then open it from its new place or install it again.",
                                 "zRelay가 옮겨졌거나 지워졌습니다. 종료한 뒤 옮긴 곳에서 열거나 다시 설치하세요."))
            showError()
            return
        }
        process.arguments = connectArguments()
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
        session.retry()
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
            case let .failure(error): self.show(Problem(error.message))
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
            self.show(Problem(JoinError.timeout.message))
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
        prompt.messageText = invalid ? text("Enter exactly six digits", "숫자 6자리를 입력하세요") :
            text("Enter the six-digit code from zRelay on your phone", "휴대폰의 zRelay에 보이는 6자리 코드를 입력하세요")
        let field = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 265, height: 26))
        field.setAccessibilityLabel(text("Six-digit code", "6자리 코드"))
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

    private func show(_ problem: Problem) { show(problem.title, problem.help, warning: true) }

    private func showError() { show(Problem(detail)) }

    private func cancelCheck() {
        diagnostic?.cancel()
        diagnostic = nil
    }

    // Runs only when chosen, apart from routine status reads and pings.
    @objc private func check() {
        guard !checkItem.isHidden, checkItem.isEnabled else { return }
        guard let url = Bundle.main.url(forResource: "Check", withExtension: "command") else {
            show("Tailscale", text("Check.command is missing.", "Check.command가 없습니다."), warning: true)
            return
        }
        let token = CheckCancellation()
        diagnostic = token
        updateNetwork()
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
    func dress(_ window: NetworkPanel, showing value: StatusReadout, joinFailure: Bool) {
        _ = menu(showing: value, joinFailure: joinFailure)
        offerPrimary(window)
    }

    func menu(showing value: StatusReadout, joinFailure: Bool) -> NSMenu {
        pillChoice = ({ true }, { _ in })
        setupMenu()
        worker = value.phase == .idle ? nil : Process()
        shown = value
        joinFailed = joinFailure
        phase = value.phase
        detail = value.detail
        snapshot = value.network
        peer = value.peer
        link = value.history
        if value.recovering {
            session.enter(.tunnel)
            session.enter(.disconnected)
        }
        refresh()
        return menu
    }
    #endif

    // Exercise actual menu controls on the Mac runner without starting a tunnel.
    func selfTest() {
        let screen = NSRect(x: 0, y: 0, width: 1512, height: 982)
        let visible = NSRect(x: 0, y: 0, width: 1512, height: 950)
        let detailFrame = safeDetailFrame(screenFrame: screen, visibleFrame: visible,
                                          safeAreaInsets: NSEdgeInsets(top: 37, left: 0, bottom: 0, right: 0))
        precondition(detailFrame.maxY <= visible.maxY && detailFrame.minY >= 37,
                     "Details window must stay below the camera housing")
        installed = { false }
        // Reopening always leads to the details window, and the capsule stays
        // off once it is turned off.
        var opened = 0
        presentDetails = { _ in opened += 1 }
        _ = applicationShouldHandleReopen(NSApp, hasVisibleWindows: false)
        _ = applicationShouldHandleReopen(NSApp, hasVisibleWindows: true)
        precondition(opened == 2, "Reopening must show the details window")
        var saved = true
        pillChoice = ({ saved }, { saved = $0 })
        setupMenu()
        refresh()
        precondition(stateOrder.first { !$0.isHidden } === connectItem && connectItem.title == text("Connect", "연결") &&
                     [scanItem, codeItem, retryItem, refreshItem, checkItem, stopItem].allSatisfy { $0.isHidden },
                     "Show only actions that apply")
        precondition(pillItem.state == .on && pillItem.isHidden, "Nothing hides the item here")
        togglePill()
        precondition(!saved && pillItem.state == .off && !pillItem.isHidden, "The capsule can always come back")
        worker = Process()
        let pipe = Pipe()
        input = pipe.fileHandleForWriting
        checkWords()
        display(.error, "Phone identity changed.")
        precondition(menu.items.first { stateItems.contains($0) && !$0.isHidden } === retryItem, "Put the useful action first")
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
        func rows() -> [NSMenuItem] { menu.items.filter { stateItems.contains($0) && !$0.isHidden } }
        let window = NetworkPanel(detail: true)
        display(.tunnel, "192.168.49.1")
        precondition(checkItem.isHidden, "Wait for the reported route")
        let stats = Event(Array(("@zrelay\tlinkstats\t" + testStats).utf8))!
        handle(stats, from: worker!)
        precondition(phase == .tunnel && link.latest?.active == 6 && detail == "192.168.49.1")
        precondition(!checkItem.isHidden && checkItem.isEnabled)
        // Retry stays within reach during a tunnel. A break puts it first.
        precondition(!retryItem.isHidden && retryItem.isEnabled, "Retry must stay available while connected")
        precondition(rows() == [connectItem, retryItem] && connectItem.title == text("Disconnect", "연결 해제"))
        precondition(codeItem.isHidden && scanItem.isHidden && !submitCode("001234"))
        snapshot.tailscale = .offline
        menuWillOpen(menu)
        updateNetwork()
        precondition(rows() == [connectItem, retryItem], "Rows must not move in an open menu")
        display(.approval, "Mac 12CD-3456-78EF · 192.168.49.212")
        precondition(rows() == [connectItem, retryItem] && !refreshItem.isHidden && !refreshItem.isEnabled,
                     "A row that no longer applies stops working in its place")
        menuDidClose(menu)
        precondition(rows() == [scanItem, codeItem, connectItem] && refreshItem.isHidden)
        display(.tunnel, "192.168.49.1")
        handle(stats, from: worker!)
        precondition(rows() == [retryItem, connectItem] && connectItem.isEnabled, "Put Retry first for a break")
        offerPrimary(window)
        precondition(window.buttons == [retryItem.title, connectItem.title], "Offer both in the window")
        snapshot.tailscale = .online
        updateNetwork()
        offerPrimary(window)
        precondition(rows() == [connectItem, retryItem] && window.buttons == [retryItem.title, connectItem.title],
                     "Buttons must keep their places")
        snapshot = NetworkSnapshot()
        updateNetwork()
        // Exercise Stop with a detached, hidden detail view. No live ping runs.
        let hidden = NetworkPanel(detail: true)
        details = hidden
        peer.selected = true
        peer.name = "Sample peer"
        peer.latency = 238
        peer.fresh = true
        peer.direct = true
        peer.history = [PeerSample(result: .reply(latencyMs: 238, path: "ICMP"), path: "Direct", at: Date())]
        updateNetwork()
        func named() -> Bool { hidden.labels.contains { ($0.stringValue + ($0.toolTip ?? "")).contains("Sample peer") } }
        precondition(named() && hidden.hasHistory && hidden.labels.contains { $0.stringValue == "192.168.49.1" })
        stopPeer()
        precondition(!named() && stopItem.isHidden && link.latest?.active == 6)

        // A lost link recovers on its own: no request to act.
        let calm = text("Reconnecting", "다시 연결 중")
        for step in ["disconnected\t", "searching\t", "connecting\t192.168.49.1"] {
            handle(Event(Array(("@zrelay\t" + step).utf8))!, from: worker!)
            precondition(readout.title == calm && readout.note.isEmpty && readout.prompt == .unneeded && codeItem.isHidden &&
                         !retryItem.isHidden, "Recovery must stay calm: \(step)")
        }
        precondition(link.latest == nil && !hidden.hasHistory && checkItem.isHidden)
        display(.approval, "Phone identity changed. Mac 12CD-3456-78EF · 192.168.49.212 · Check both on the phone and allow.")
        display(.connecting, "192.168.49.1")
        precondition(session.recovering && readout.prompt == .possible, "Another phone needs a new prompt")
        installed = { true }
        precondition(readout.prompt == .unneeded, "An installed helper needs no password")
        installed = { false }
        display(.tunnel, "192.168.49.1")
        precondition(!session.recovering)
        handle(stats, from: worker!)
        retry()
        handle(stats, from: worker!)
        precondition(link.latest == nil)
        precondition(phase == .searching && checkItem.isHidden)
        // Retry from a tunnel keeps the approval, so it is a recovery.
        precondition(readout.title == calm && readout.note.isEmpty)
        display(.connecting, "192.168.49.1")
        precondition(!retryItem.isHidden && retryItem.isEnabled && readout.prompt == .unneeded)
        disconnect()
        precondition(phase == .stopping && !connectItem.isEnabled && readout.note.isEmpty)
        try! pipe.fileHandleForWriting.close()
        precondition(pipe.fileHandleForReading.readDataToEndOfFile() == Data(("code 001234\nexpect \(pin)\nr\n" +
            "expect \(pin)\nr\nexpect \(secondPin)\nr\nexpect \(secondPin)\nexpect \(secondPin)\nr\nr\nq\n").utf8))
    }

    // What people see for the lines of Connect, in the words that it sends.
    private func checkWords() {
        let lost = text("Lost contact with the phone. Trying again.", "휴대폰과 연결이 끊겼습니다. 다시 시도하고 있습니다.")
        let missing = text("Phone not found. Turn on All apps, restart sharing and check Wi-Fi and Local Network permission.",
                           "휴대폰을 찾지 못했습니다. 모든 앱을 켜고 공유를 다시 시작한 뒤 Wi-Fi와 로컬 네트워크 권한을 확인하세요.")
        let help = text("Turn on All apps, restart sharing and check Wi-Fi and Local Network permission.",
                        "모든 앱을 켜고 공유를 다시 시작한 뒤 Wi-Fi와 로컬 네트워크 권한을 확인하세요.")
        let approval = text("Mac 12CD-3456-78EF · 192.168.49.212 · Check both on the phone and allow.",
                            "Mac 12CD-3456-78EF · 192.168.49.212 · 휴대폰에서 두 값을 확인하고 승인하세요.")
        let changed = text("Phone identity changed.", "휴대폰 식별자가 바뀌었습니다."), match = text("Allow only if both match.", "둘 다 같을 때만 승인하세요.")
        let vpn = text("Check the phone's Wi-Fi link and other VPN routes.", "휴대폰 Wi-Fi 연결과 다른 VPN 경로를 확인하세요.")
        let reconnecting = text("Reconnecting", "다시 연결 중"), allow = text("Allow on your phone", "휴대폰에서 승인하세요")
        let cancel = text("Cancel", "취소"), silent = text("No reply", "응답 없음"), window = NetworkPanel(detail: true)
        display(.searching)
        for (line, title, note, filled) in [
            ("searching\t", text("Looking for your phone", "휴대폰 찾는 중"), "", scanItem.title),
            ("searching\t", text("Looking for your phone", "휴대폰 찾는 중"), "", scanItem.title),
            ("searching\t" + missing, text("Phone not found", "휴대폰을 찾지 못함"), help, retryItem.title),
            ("approval\t" + approval, allow, match, nil),
            ("approval\t" + changed + " " + approval, allow, changed + " " + match, nil),
            ("connecting\t192.168.49.1", text("Allow zRelay-Connect", "zRelay-Connect를 허용하세요"),
             text("This Mac asks for the password only once.", "암호는 이번 한 번만 묻습니다."), nil),
            ("disconnected\t" + text("No approval yet. Open zRelay on your phone.", "아직 승인되지 않았습니다. 휴대폰에서 zRelay를 여세요."),
             text("No approval yet", "아직 승인되지 않았습니다"), text("Open zRelay on your phone.", "휴대폰에서 zRelay를 여세요."), retryItem.title),
            ("connecting\t192.168.49.1", text("Connecting", "연결 중"), "", nil),
            ("tunnel\t192.168.49.1", text("Connected", "연결됨"), "", nil),
            ("disconnected\t" + lost, reconnecting, "", retryItem.title),
            ("disconnected\t" + missing, reconnecting, help, retryItem.title),
            ("disconnected\t" + vpn, reconnecting, vpn, retryItem.title),
            ("connecting\t192.168.49.1", reconnecting, "", retryItem.title),
            ("tunnel\t192.168.49.1", text("Connected", "연결됨"), "", nil),
            ("error\t" + text("The phone declined this Mac.", "휴대폰에서 이 Mac의 연결을 거절했습니다."),
             text("The phone declined this Mac", "휴대폰에서 이 Mac의 연결을 거절했습니다"), "", retryItem.title)
        ] as [(String, String, String, String?)] {
            handle(Event(Array(("@zrelay\t" + line).utf8))!, from: worker!)
            window.update(readout)
            offerPrimary(window)
            for view in [panel, window] {
                let shown = view.labels.map { $0.stringValue }
                precondition(shown.first == title && (note.isEmpty || shown.contains(note)) && readout.note == note, "\(line): \(shown)")
                precondition(phase != .approval || shown.contains("12CD-3456-78EF") && shown.contains("192.168.49.212"),
                             "Show both values to compare")
                let gone = line.hasSuffix(lost) || line.hasSuffix(missing) && title == reconnecting
                precondition(view.spokenHops.isEmpty == !(phase == .tunnel || gone), "Show the path only if there is a place to name")
                precondition(shown.contains(silent) == gone && view.spokenHops.contains { $0.contains(silent) } == gone)
                precondition(view.clipped.isEmpty, "Text must fit: \(view.clipped)")
            }
            precondition(window.filled == (filled.map { [$0] } ?? []), "\(line): \(window.filled)")
            precondition(connectItem.title == (phase == .tunnel ? text("Disconnect", "연결 해제") : cancel) && connectItem.isEnabled)
            precondition(phase == .tunnel || !scanItem.isHidden == phase.canPair, "Another phone stays within reach")
            func every(_ menu: NSMenu) -> [NSMenuItem] { menu.items.flatMap { [$0] + ($0.submenu.map(every) ?? []) } }
            let texts = [panel, window].flatMap { readableText(in: $0.view) } + every(menu).flatMap { [$0.title, $0.toolTip ?? ""] }
            precondition(!(texts + [readout.summary]).contains(where: isJoined), "Two facts are two elements")
        }
        // Values to compare are never hidden, however Connect words them.
        display(.approval, "New words · 192.168.49.212")
        precondition(readout.note == "New words\n192.168.49.212")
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
    precondition(connectArguments() == ["-ui", "-lang", language, "-mac-primary"])
    var stream = Stream()
    precondition(stream.read(Data("@zrelay\texpected\tset\n@zrelay\texpected\tclear\n".utf8)).count == 2,
                 "Recognize target acknowledgements")
    precondition(stream.read(Data("@zrelay\texpected\tother\n".utf8)).isEmpty)
    let data = Data("other\n@zrelay\tfake\t\n@zrelay\tapproval\t\n@zrelay\terror\t연결 실패\n".utf8)
    let events = data.flatMap { stream.read(Data([$0])) }
    precondition(events.count == 2 && events.first?.phase == .approval && events.last?.detail == "연결 실패")
    precondition(stream.read(Data((String(repeating: "a", count: 8200) + "@zrelay\ttunnel\t\n").utf8)).isEmpty)
    precondition(stream.read(Data("@zrelay\tsearching\t1\n@zrelay\tdisconnected\t\n".utf8)).count == 2)
}

// The permission is announced only while macOS is about to ask for it.
func checkSession() {
    var session = Session()
    for phase in [Phase.searching, .approval, .connecting] { session.enter(phase) }
    precondition(session.prompt == .expected && !session.recovering)
    session.enter(.tunnel)
    for phase in [Phase.disconnected, .searching, .disconnected, .connecting] {
        session.enter(phase)
        precondition(session.recovering && session.prompt == .unneeded)
    }
    // An approval can belong to another phone. Promise nothing after it.
    session.enter(.approval)
    session.enter(.connecting)
    precondition(session.prompt == .possible && session.recovering)
    session.enter(.tunnel)
    session.enter(.disconnected)
    precondition(session.prompt == .unneeded)
    session.enter(.error)
    session.enter(.searching)
    session.enter(.connecting)
    precondition(session.prompt == .possible && !session.recovering)
    session.enter(.disconnected)
    precondition(!session.recovering && session.prompt == .possible, "Promise nothing before it worked again")
    session.enter(.stopping)
    session.enter(.connecting)
    precondition(session.prompt == .expected, "Each Connect process asks for itself")
    var fresh = Session()
    for phase in [Phase.searching, .connecting, .disconnected, .connecting] { fresh.enter(phase) }
    precondition(!fresh.recovering && fresh.prompt == .possible, "The first prompt may still be open")
}

// A 1512-point screen whose camera housing spans x 663...848.
func checkBarPlacement() {
    let screen = NSRect(x: 0, y: 0, width: 1512, height: 982)
    let full: CGFloat = 76, glyph: CGFloat = 33
    func sight(_ x: CGFloat, _ width: CGFloat, seen: Bool?, menuBar: Bool? = true) -> BarSight {
        BarSight(item: NSRect(x: x, y: 944, width: width, height: 38), unoccluded: seen, listed: seen, menuBar: menuBar,
                 screen: screen, safeTop: 38, left: NSRect(x: 0, y: 944, width: 663, height: 38),
                 right: NSRect(x: 848, y: 944, width: 664, height: 38))
    }
    func place(_ sight: BarSight, compact: Bool = false) -> BarPlacement { barPlacement(sight, compact: compact, fullWidth: full) }

    precondition(place(sight(1000, full, seen: true)) == .full)
    precondition(place(sight(800, full, seen: false)) == .glyph, "Drop the number first")
    precondition(place(sight(800, glyph, seen: false), compact: true) == .pill)
    // No window yet, a hidden menu bar, or signals that disagree add nothing.
    precondition(place(BarSight()) == .nothing)
    precondition(place(sight(800, full, seen: false, menuBar: false)) == .nothing, "Full screen hides every item")
    precondition(place(sight(800, full, seen: false, menuBar: nil)) == .nothing)
    precondition(place(sight(800, full, seen: true)) == .nothing)
    precondition(place(sight(800, full, seen: nil)) == .nothing)
    // Hidden is hidden, wherever macOS moved the item along the menu bar.
    for x in [-60, 300, 640, 800] as [CGFloat] {
        precondition(place(sight(x, full, seen: false)) == .glyph && place(sight(x, glyph, seen: false), compact: true) == .pill,
                     "A hidden item needs help at \(x)")
        precondition(place(sight(x, full, seen: false, menuBar: false)) == .nothing)
    }
    // In the free area both signals may simply not work on this Mac.
    let free = sight(1000, full, seen: false)
    precondition(place(free) == .nothing, "Do not trust signals that never worked")
    precondition(barPlacement(free, compact: false, fullWidth: full, known: true) == .glyph &&
                 barPlacement(free, compact: true, fullWidth: full, known: true) == .pill)
    var split = sight(800, full, seen: false)
    split.listed = true
    precondition(place(split) == .nothing)
    split = sight(800, full, seen: false)
    split.item = NSRect(x: 0, y: -40, width: full, height: 38)
    precondition(place(split) == .nothing, "This window may never have had a place")
    precondition(barPlacement(split, compact: false, fullWidth: full, known: true) == .glyph)
    // A display without a housing never needs the capsule.
    var plain = BarSight(item: NSRect(x: 4000, y: 1410, width: full, height: 30), unoccluded: true, listed: nil, menuBar: nil,
                         screen: NSRect(x: 0, y: 0, width: 5120, height: 1440), safeTop: 0, left: nil, right: nil)
    precondition(place(plain) == .full && place(plain, compact: true) == .full)
    for signal in [false, nil] as [Bool?] {
        plain.unoccluded = signal
        precondition(place(plain, compact: true) == .full, "The number returns without the visibility signals")
    }
    // An item past the left edge still belongs to the screen of its row.
    precondition(screenIndex(for: NSRect(x: -90, y: 944, width: 76, height: 38), in: [screen]) == 0)
    let upper = NSRect(x: 0, y: 982, width: 1512, height: 900)
    precondition(screenIndex(for: NSRect(x: -90, y: 1840, width: 76, height: 38), in: [screen, upper]) == 1)
    precondition(screenIndex(for: NSRect(x: 0, y: -400, width: 76, height: 38), in: [screen, upper]) == nil)

    // Simulate items anchored on the right. Every position settles once.
    for edge in stride(from: CGFloat(700), through: 1100, by: 1) {
        var placer = BarPlacer(), changes = 0
        for second in 0..<40 {
            let width = placer.compact ? glyph : full, x = edge - width
            let before = placer.placement
            placer.check(at: Double(second), fullWidth: full) { sight(x, width, seen: x >= 848) }
            if placer.placement != before { changes += 1 }
        }
        precondition(changes <= 2, "The item must not switch back and forth at \(edge)")
        precondition(placer.placement != .pill || edge - glyph < 848)
        precondition(edge - full < 848 || placer.placement == .full)
    }
    // macOS can also refuse the number where it seems to fit, and move the
    // hidden item anywhere. One try is enough until there is more room.
    for limit in [900, 950, 1000] as [CGFloat] {
        for edge in stride(from: CGFloat(850), through: 1100, by: 5) {
            var placer = BarPlacer(), changes = 0, late = 0
            for second in 0..<120 {
                let width = placer.compact ? glyph : full, fits = edge - width >= limit
                let before = placer.placement
                placer.check(at: Double(second), fullWidth: full) { sight(fits ? edge - width : -200, width, seen: fits) }
                if placer.placement != before { changes += 1; late += second > 60 ? 1 : 0 }
            }
            precondition(changes <= 4 && late == 0, "The item must settle at \(edge), limit \(limit)")
        }
    }
    // A number that came back and stayed has not failed. Later crowds do not
    // keep it away from the same place.
    var menu = BarPlacer(), second = 0.0
    func pass(_ checks: Int, edge: CGFloat, limit: CGFloat) {
        for _ in 0..<checks {
            let width = menu.compact ? glyph : full, fits = edge - width >= limit
            menu.check(at: second, fullWidth: full) { sight(fits ? edge - width : -200, width, seen: fits) }
            second += 1
        }
    }
    pass(3, edge: 1000, limit: 848)
    for round in 1...3 {
        pass(4, edge: 900, limit: 848)
        precondition(menu.placement == .glyph, "A crowd takes the number, round \(round)")
        pass(12, edge: 1000, limit: 848)
        precondition(menu.placement == .full && !menu.compact, "The number returns to a place that worked, round \(round)")
    }
    // One that disappears again at once is not tried a second time.
    pass(4, edge: 900, limit: 848)
    pass(12, edge: 1000, limit: 950)
    precondition(menu.placement == .glyph)
    pass(12, edge: 1000, limit: 848)
    precondition(menu.placement == .glyph, "Wait for more room after a failed return")
    pass(4, edge: 1012, limit: 848)
    precondition(menu.placement == .full)
    // Room returns only with a margin.
    precondition(place(sight(860, glyph, seen: true), compact: true) == .glyph)
    precondition(place(sight(848 + 12 + full - glyph, glyph, seen: true), compact: true) == .full)
    // One odd reading changes nothing, and an early check does not look.
    var placer = BarPlacer(), looks = 0
    for second in 0..<2 { placer.check(at: Double(second), fullWidth: full) { sight(1000, full, seen: true) } }
    for time in [2, 2.01, 2.02] {
        placer.check(at: time, fullWidth: full) { looks += 1; return sight(800, full, seen: false) }
    }
    precondition(looks == 1, "Look at the windows once a second")
    precondition(placer.placement == .full && !placer.compact)
    placer.check(at: 3, fullWidth: full) { sight(800, full, seen: false) }
    precondition(placer.placement == .glyph && placer.compact)
    // On a display without a housing the number is back after two checks.
    for second in 4..<6 { placer.check(at: Double(second), fullWidth: full) { plain } }
    precondition(placer.placement == .full && !placer.compact)

    let housing = sight(0, 1, seen: nil).housing!
    let pill = pillFrame(housing: housing, content: 400)
    precondition(pill.width == housing.width && pill.maxY <= housing.minY && pill.midX == housing.midX)
    precondition(pillFrame(housing: housing, content: 60).width < housing.width)
}

private func checkInstalledVersion() {
    precondition(installedVersion(of: "/opt/homebrew/Cellar/zrelay/1.2.0/libexec/zRelay.app") == "/opt/homebrew/opt/zrelay/libexec/zRelay.app")
    precondition(installedVersion(of: "/usr/local/Cellar/zrelay/1.2.0_1/libexec/zRelay.app") == "/usr/local/opt/zrelay/libexec/zRelay.app")
    for other in ["/Applications/zRelay.app", "/Cellar/zRelay.app", "/a/Cellar/b/Cellar/zrelay/1/zRelay.app"] {
        precondition(installedVersion(of: other) == nil)
    }
    let now = Date()
    for (a, b) in [((now, 5), (now, 9)), ((now, 9), (now + 1, 5)), ((nil, 9), (now, 5)), ((nil, 5), (nil, 9))] as [((Date?, pid_t), (Date?, pid_t))] {
        precondition(startedBefore(a, b) && !startedBefore(b, a) && !startedBefore(a, a))
    }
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
        checkSession()
        checkInstalledVersion()
        checkBarPlacement()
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
