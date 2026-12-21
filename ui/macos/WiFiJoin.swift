import AppKit
import AVFoundation
import CoreWLAN
import Vision

// A QR code is untrusted. Never pass its text, SSID or password to Connect,
// the shell, persistence or diagnostics. Match SSIDs as bytes, not normalized Unicode.
struct WiFiQR {
    let ssid: String
    let password: String
    private let phone: String?
    var expectation: String { "expect " + (phone ?? "clear") }
    var acknowledgement: String { phone == nil ? "clear" : "set" }

    init?(_ raw: String) {
        guard raw.utf8.count <= 512, raw.hasPrefix("WIFI:"), raw.hasSuffix(";;"),
              raw.unicodeScalars.allSatisfy({ !CharacterSet.controlCharacters.contains($0) &&
                                            !CharacterSet.newlines.contains($0) }) else { return nil }
        var fields = [String: String]()
        var field = ""
        var escaped = false
        for scalar in raw.dropFirst(5).dropLast().unicodeScalars {
            if escaped {
                guard "\\;,:\"".unicodeScalars.contains(scalar) else { return nil }
                field.unicodeScalars.append(scalar)
                escaped = false
            } else if scalar == "\\" {
                escaped = true
            } else if scalar == ";" {
                let parts = field.split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false)
                guard parts.count == 2 else { return nil }
                let key = String(parts[0])
                guard ["T", "S", "P", "Z"].contains(key), fields[key] == nil else { return nil }
                fields[key] = String(parts[1])
                field = ""
            } else {
                field.unicodeScalars.append(scalar)
            }
        }
        guard !escaped, field.isEmpty, fields["T"] == "WPA",
              let name = fields["S"], (1...32).contains(name.utf8.count),
              !name.trimmingCharacters(in: .whitespaces).isEmpty,
              let pass = fields["P"], (8...63).contains(pass.utf8.count) else { return nil }
        if let key = fields["Z"] {
            guard key.utf8.count == 64, key.utf8.allSatisfy({ (48...57).contains($0) ||
                (65...70).contains($0) || (97...102).contains($0) }) else { return nil }
        }
        phone = fields["Z"]?.uppercased()
        ssid = name
        password = pass
    }

    static let security: [CWSecurity] = [.wpa2Personal, .wpa3Personal, .wpa3Transition, .wpaPersonalMixed]
    func matches(_ name: Data?, _ security: CWSecurity) -> Bool {
        name == Data(ssid.utf8) && Self.security.contains(security)
    }

    func associate(cancelled: () -> Bool) throws {
        guard !cancelled() else { throw CancellationError() }
        guard let interface = CWWiFiClient.shared().interface(), interface.powerOn() else {
            throw JoinError.wifiOff
        }
        if matches(interface.ssidData(), interface.security()) { return }
        let name = Data(ssid.utf8)
        let networks: Set<CWNetwork>
        do { networks = try interface.scanForNetworks(withSSID: name) }
        catch { throw JoinError.unavailable }
        guard let network = networks.filter({ candidate in
            candidate.ssidData == name && !candidate.supportsSecurity(.none) &&
                Self.security.contains(where: candidate.supportsSecurity)
        }).max(by: { $0.rssiValue < $1.rssiValue }) else { throw JoinError.unavailable }
        // A scan can outlive a disconnect or process exit.
        guard !cancelled() else { throw CancellationError() }
        do { try interface.associate(to: network, password: password) }
        catch { throw JoinError.joinFailed }
        guard matches(interface.ssidData(), interface.security()) else { throw JoinError.joinFailed }
    }
}

enum JoinError: Error {
    case camera, permission, invalidQR, location, wifiOff, unavailable, joinFailed, timeout

    var message: String {
        switch self {
        case .camera:
            return text("No camera is available. Check your camera and try again.",
                        "카메라를 사용할 수 없습니다. 카메라를 확인한 뒤 다시 시도하세요.")
        case .permission:
            return text("Allow camera access for zRelay in System Settings → Privacy & Security → Camera, then scan again.",
                        "시스템 설정 → 개인정보 보호 및 보안 → 카메라에서 zRelay를 허용한 뒤 다시 스캔하세요.")
        case .invalidQR:
            return text("Show the Wi-Fi QR code in zRelay on your phone. Only protected Wi-Fi is supported.",
                        "휴대전화의 zRelay에서 Wi-Fi QR 코드를 보여 주세요. 암호화된 Wi-Fi만 지원합니다.")
        case .location:
            return text("To verify the Wi-Fi name, allow zRelay in System Settings → Privacy & Security → Location Services, then scan again.",
                        "Wi-Fi 이름을 확인하려면 시스템 설정 → 개인정보 보호 및 보안 → 위치 서비스에서 zRelay를 허용한 뒤 다시 스캔하세요.")
        case .wifiOff:
            return text("Turn on Wi-Fi on this Mac and scan again.", "이 Mac에서 Wi-Fi를 켜고 다시 스캔하세요.")
        case .unavailable:
            return text("Could not find the protected Wi-Fi network. Keep sharing on the phone and scan again.",
                        "암호화된 Wi-Fi를 찾지 못했습니다. 휴대전화에서 공유를 켠 상태로 다시 스캔하세요.")
        case .joinFailed:
            return text("Could not verify the Wi-Fi connection. Check sharing on the phone and scan the current QR code.",
                        "Wi-Fi 연결을 확인하지 못했습니다. 휴대전화에서 공유 상태를 확인하고 현재 QR 코드를 다시 스캔하세요.")
        case .timeout:
            return text("Connect did not respond. Disconnect and reconnect before scanning again.",
                        "Connect가 응답하지 않습니다. 연결을 해제하고 다시 연결한 뒤 스캔하세요.")
        }
    }
}

// Vision supports macOS 12. The capture session and all frame processing are
// confined to one queue. Only a validated Wi-Fi profile reaches the main queue.
private final class Camera: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate {
    private let queue = DispatchQueue(label: "ai.twolab.zrelay.camera", qos: .userInitiated)
    private let session = AVCaptureSession()
    private var nextFrame = 0.0
    private var active = false
    private let result: @MainActor (Result<WiFiQR, JoinError>) -> Void

    init(_ result: @escaping @MainActor (Result<WiFiQR, JoinError>) -> Void) { self.result = result }

    func start(preview: AVCaptureVideoPreviewLayer) {
        preview.session = session
        queue.async { [self] in
            let output = AVCaptureVideoDataOutput()
            guard let device = AVCaptureDevice.default(for: .video),
                  let input = try? AVCaptureDeviceInput(device: device),
                  session.canAddInput(input) else { finish(.failure(.camera)); return }
            session.addInput(input)
            guard session.canAddOutput(output) else { finish(.failure(.camera)); return }
            output.alwaysDiscardsLateVideoFrames = true
            output.setSampleBufferDelegate(self, queue: queue)
            session.addOutput(output)
            active = true
            session.startRunning()
            if !session.isRunning { finish(.failure(.camera)) }
        }
    }

    func stop() {
        queue.async { [self] in
            active = false
            if session.isRunning { session.stopRunning() }
        }
    }

    private func finish(_ value: Result<WiFiQR, JoinError>) {
        active = false
        if session.isRunning { session.stopRunning() }
        DispatchQueue.main.async { [result] in result(value) }
    }

    func captureOutput(_ output: AVCaptureOutput, didOutput sampleBuffer: CMSampleBuffer,
                       from connection: AVCaptureConnection) {
        let now = ProcessInfo.processInfo.systemUptime
        guard active, now >= nextFrame, let image = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
        nextFrame = now + 0.2
        do {
            if let wifi = try QRScanner.decode(VNImageRequestHandler(cvPixelBuffer: image)) { finish(.success(wifi)) }
        } catch JoinError.invalidQR {
            finish(.failure(.invalidQR))
        } catch {
            finish(.failure(.camera))
        }
    }
}

@MainActor
final class QRScanner: NSObject, NSWindowDelegate {
    private var camera: Camera?
    private var window: NSWindow?
    private var completion: ((Result<WiFiQR, JoinError>?) -> Void)?

    nonisolated static func decode(_ request: VNImageRequestHandler) throws -> WiFiQR? {
        let barcodes = VNDetectBarcodesRequest()
        barcodes.symbologies = [.qr]
        try request.perform([barcodes])
        return try parse(barcodes.results?.map(\.payloadStringValue) ?? [])
    }

    nonisolated static func parse(_ payloads: [String?]) throws -> WiFiQR? {
        guard !payloads.isEmpty else { return nil }
        guard payloads.count == 1, let message = payloads[0], let wifi = WiFiQR(message) else {
            throw JoinError.invalidQR
        }
        return wifi
    }

    func scan(_ completion: @escaping (Result<WiFiQR, JoinError>?) -> Void) {
        self.completion = completion
        AVCaptureDevice.requestAccess(for: .video) { [weak self] allowed in
            DispatchQueue.main.async {
                guard let self = self, self.completion != nil else { return }
                if allowed { self.showPreview() } else { self.finish(.failure(.permission)) }
            }
        }
    }

    static func previewView() -> (view: NSView, layer: AVCaptureVideoPreviewLayer) {
        let view = NSView(frame: NSRect(x: 0, y: 0, width: 400, height: 318))
        let instructions = NSTextField(wrappingLabelWithString: text(
            "Show the Wi-Fi QR code from zRelay on your phone. The camera stops after one minute.",
            "휴대전화에서 zRelay의 Wi-Fi QR 코드를 보여 주세요. 카메라는 1분 뒤에 꺼집니다."))
        instructions.frame = NSRect(x: 18, y: 260, width: 364, height: 42)
        view.addSubview(instructions)
        let preview = NSView(frame: NSRect(x: 20, y: 52, width: 360, height: 202))
        preview.wantsLayer = true
        let layer = AVCaptureVideoPreviewLayer()
        layer.backgroundColor = NSColor.black.cgColor
        layer.videoGravity = .resizeAspect
        preview.layer = layer
        view.addSubview(preview)
        let cancel = NSButton(title: text("Cancel", "취소"), target: nil, action: #selector(NSWindow.performClose(_:)))
        cancel.keyEquivalent = "\u{1b}"
        cancel.frame = NSRect(x: 287, y: 9, width: 98, height: 32)
        view.addSubview(cancel)
        return (view, layer)
    }

    private func showPreview() {
        let (view, layer) = Self.previewView()
        let panel = NSWindow(contentRect: view.bounds, styleMask: [.titled, .closable], backing: .buffered, defer: false)
        panel.isReleasedWhenClosed = false
        panel.title = text("Scan Wi-Fi QR code", "Wi-Fi QR 코드 스캔")
        panel.contentView = view
        panel.delegate = self
        window = panel
        panel.center()
        NSApp.activate(ignoringOtherApps: true)
        panel.makeKeyAndOrderFront(nil)
        let camera = Camera { [weak self] result in
            guard let self = self, self.window != nil else { return }
            self.closePreview()
            switch result {
            case let .failure(error): self.finish(.failure(error))
            case let .success(wifi): self.confirm(wifi)
            }
        }
        self.camera = camera
        camera.start(preview: layer)
        DispatchQueue.main.asyncAfter(deadline: .now() + 60) { [weak self] in
            if self?.window != nil { self?.finish(.failure(.invalidQR)) }
        }
    }

    func windowWillClose(_ notification: Notification) {
        window = nil
        finish(nil)
    }

    private func closePreview() {
        camera?.stop()
        camera = nil
        window?.delegate = nil
        window?.close()
        window = nil
    }

    static func confirmation(_ ssid: String) -> NSAlert {
        let alert = NSAlert()
        alert.icon = NSImage(systemSymbolName: "wifi", accessibilityDescription: nil)
        alert.messageText = text("Join “\(ssid)”?", "‘\(ssid)’에 연결할까요?")
        alert.informativeText = text(
            "This may switch your current Wi-Fi network. macOS requires location access to verify the network name. zRelay does not request coordinates.",
            "현재 Wi-Fi 네트워크가 바뀔 수 있습니다. macOS에서 네트워크 이름을 확인하려면 위치 권한이 필요합니다. zRelay는 좌표를 요청하지 않습니다.")
        alert.addButton(withTitle: text("Join", "연결"))
        alert.addButton(withTitle: text("Cancel", "취소"))
        return alert
    }

    private func confirm(_ wifi: WiFiQR) {
        let alert = Self.confirmation(wifi.ssid)
        guard alert.runModal() == .alertFirstButtonReturn, completion != nil else { finish(nil); return }
        finish(.success(wifi))
    }

    func cancel() { finish(nil) }

    private func finish(_ result: Result<WiFiQR, JoinError>?) {
        let reply = completion
        completion = nil
        closePreview()
        reply?(result)
    }
}
