// Render the same paths as docs/icon.svg at each native icon resolution.
import AppKit

let directory = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
for size in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let pixels = size * scale
        let image = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
                                     bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                     colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        NSGraphicsContext.saveGraphicsState()
        let context = NSGraphicsContext(bitmapImageRep: image)!
        NSGraphicsContext.current = context
        let ratio = CGFloat(pixels) / 108
        context.cgContext.scaleBy(x: ratio, y: ratio)
        NSColor(white: 16 / 255.0, alpha: 1).setFill()
        NSBezierPath(roundedRect: NSRect(x: 0, y: 0, width: 108, height: 108), xRadius: 26, yRadius: 26).fill()
        NSColor.white.set()
        let path = NSBezierPath()
        path.lineWidth = 7
        path.lineCapStyle = .round
        path.lineJoinStyle = .round
        path.move(to: NSPoint(x: 34, y: 73))
        path.line(to: NSPoint(x: 74, y: 73))
        path.line(to: NSPoint(x: 34, y: 35))
        path.line(to: NSPoint(x: 74, y: 35))
        path.stroke()
        NSBezierPath(ovalIn: NSRect(x: 26, y: 65, width: 16, height: 16)).fill()
        NSBezierPath(ovalIn: NSRect(x: 66, y: 27, width: 16, height: 16)).fill()
        NSGraphicsContext.restoreGraphicsState()
        let suffix = scale == 1 ? "" : "@2x"
        let file = directory.appendingPathComponent("icon_\(size)x\(size)\(suffix).png")
        try image.representation(using: .png, properties: [:])!.write(to: file)
    }
}
