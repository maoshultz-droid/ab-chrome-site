// Draw at each native resolution. Coordinates use a 1024-point, bottom-left canvas.
import AppKit

let output = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
func rgb(_ value: Int) -> NSColor {
    NSColor(srgbRed: CGFloat(value >> 16) / 255,
            green: CGFloat((value >> 8) & 255) / 255,
            blue: CGFloat(value & 255) / 255, alpha: 1)
}

func render(_ pixels: Int, to file: String) throws {
    let image = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
        bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
        colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    defer { NSGraphicsContext.restoreGraphicsState() }
    let context = NSGraphicsContext(bitmapImageRep: image)!
    NSGraphicsContext.current = context
    let scale = CGFloat(pixels) / 1024
    context.cgContext.scaleBy(x: scale, y: scale)
    let tile = NSBezierPath(roundedRect: NSRect(x: 100,y: 100,width: 824,height: 824),
                            xRadius: 186, yRadius: 186)
    context.cgContext.saveGState()
    context.cgContext.setShadow(offset: CGSize(width: 0, height: -14*scale),
                                blur: 24*scale, color: NSColor.black.withAlphaComponent(0.28).cgColor)
    rgb(0x112749).setFill()
    tile.fill()
    context.cgContext.restoreGState()
    NSGradient(starting: rgb(0x174974), ending: rgb(0x08132E))!.draw(in: tile, angle: -64)
    NSColor.white.withAlphaComponent(0.16).setStroke()
    tile.lineWidth = 5
    tile.stroke()

    // Two-tone shield with an open, ascending check mark.
    let shield = NSBezierPath()
    shield.move(to: NSPoint(x: 512,y: 818))
    shield.line(to: NSPoint(x: 785,y: 710))
    shield.line(to: NSPoint(x: 785,y: 545))
    shield.curve(to: NSPoint(x: 512,y: 208), controlPoint1: NSPoint(x: 785,y: 383),
                 controlPoint2: NSPoint(x: 680,y: 274))
    shield.curve(to: NSPoint(x: 239,y: 545), controlPoint1: NSPoint(x: 344,y: 274),
                 controlPoint2: NSPoint(x: 239,y: 383))
    shield.line(to: NSPoint(x: 239,y: 710))
    shield.close()
    NSGradient(starting: rgb(0x9BFFE4), ending: rgb(0x0BC9AC))!.draw(in: shield, angle: -75)
    shield.addClip()
    NSColor.white.withAlphaComponent(0.18).setFill()
    NSBezierPath(rect: NSRect(x: 0,y: 0,width: 512,height: 1024)).fill()
    let check = NSBezierPath()
    check.move(to: NSPoint(x: 359,y: 529))
    check.line(to: NSPoint(x: 469,y: 422))
    check.line(to: NSPoint(x: 666,y: 633))
    check.lineJoinStyle = .round
    check.lineCapStyle = .round
    check.lineWidth = pixels <= 32 ? 94 : 78
    rgb(0x0B2343).setStroke()
    check.stroke()
    context.flushGraphics()
    try image.representation(using: .png, properties: [:])!.write(to: output.appendingPathComponent(file))
}

for size in [16,32,128,256,512] {
    let prefix = "icon_\(size)x\(size)"
    try render(size, to: prefix + ".png")
    try render(size * 2, to: prefix + "@2x.png")
}
