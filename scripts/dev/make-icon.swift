// 由图标源文件生成 AppIcon.iconset 的各尺寸 PNG（scripts/dev/make-icon.sh 调用）。只读源文件、只写给定的输出目录。
// 源文件是 SVG 时按原样画（SVG 自己负责圆角底和留边）；是 PNG/JPG 插画时，居中裁成正方形，
// 放进 macOS 图标网格的圆角方块（1024 画布里内容 824×824、圆角 185），再描一圈 12% 黑的细边。
import AppKit
let args = CommandLine.arguments
guard args.count == 3, let src = NSImage(contentsOfFile: args[1]) else { FileHandle.standardError.write("用法：make-icon.swift <svg|png|jpg> <iconset 目录>\n".data(using: .utf8)!); exit(2) }
let isRaster = ["png", "jpg", "jpeg"].contains(URL(fileURLWithPath: args[1]).pathExtension.lowercased())

func draw(px: Int) {
    let s = CGFloat(px) / 1024
    guard isRaster, let cg = src.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
        src.draw(in: NSRect(x: 0, y: 0, width: px, height: px), from: .zero, operation: .copy, fraction: 1)
        return
    }
    let tile = NSRect(x: 100 * s, y: 100 * s, width: 824 * s, height: 824 * s)
    let path = NSBezierPath(roundedRect: tile, xRadius: 185 * s, yRadius: 185 * s)
    NSGraphicsContext.saveGraphicsState()
    path.addClip()
    let side = min(cg.width, cg.height)
    let crop = CGRect(x: (cg.width - side) / 2, y: (cg.height - side) / 2, width: side, height: side)
    if let sq = cg.cropping(to: crop) { NSGraphicsContext.current?.cgContext.draw(sq, in: tile) }
    NSGraphicsContext.restoreGraphicsState()
    NSColor.black.withAlphaComponent(0.12).setStroke()
    let border = NSBezierPath(roundedRect: tile.insetBy(dx: 0.5 * s, dy: 0.5 * s), xRadius: 185 * s, yRadius: 185 * s)
    border.lineWidth = max(1 * s, 0.5)
    border.stroke()
}

let sizes: [(String, Int)] = [("16x16", 16), ("16x16@2x", 32), ("32x32", 32), ("32x32@2x", 64), ("128x128", 128), ("128x128@2x", 256),
                              ("256x256", 256), ("256x256@2x", 512), ("512x512", 512), ("512x512@2x", 1024)]
for (name, px) in sizes {
    guard let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px, bitsPerSample: 8, samplesPerPixel: 4,
                                     hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0) else { exit(1) }
    rep.size = NSSize(width: px, height: px)
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    NSGraphicsContext.current?.imageInterpolation = .high
    draw(px: px)
    NSGraphicsContext.restoreGraphicsState()
    guard let png = rep.representation(using: .png, properties: [:]) else { exit(1) }
    try png.write(to: URL(fileURLWithPath: args[2]).appendingPathComponent("icon_\(name).png"))
}
