// Compile one RGBA master into macOS iconset and workspace PNG sizes.
import Foundation
import CoreGraphics
import ImageIO

let fs = FileManager.default
let input = URL(fileURLWithPath: "assets/DeClaude.icon/Assets/DeClaude.png")
let iconset = URL(fileURLWithPath: ".build/DeClaude.iconset", isDirectory: true)
let web = URL(fileURLWithPath: "internal/shell/icons", isDirectory: true)
guard let source = CGImageSourceCreateWithURL(input as CFURL, nil),
      let master = CGImageSourceCreateImageAtIndex(source, 0, nil),
      master.width == master.height, master.width >= 1024 else {
    fatalError("Expected a square icon at least 1024 pixels wide")
}
try fs.createDirectory(at: iconset, withIntermediateDirectories: true)
try fs.createDirectory(at: web, withIntermediateDirectories: true)

func render(_ output: URL, _ pixels: Int, inset: Int = 0, maskable: Bool = false) {
    let size = CGFloat(pixels)
    let canvas = CGRect(x: 0, y: 0, width: size, height: size)
    let padding = CGFloat(inset)
    let tile = canvas.insetBy(dx: padding, dy: padding)
    let ctx = CGContext(data: nil, width: pixels, height: pixels, bitsPerComponent: 8,
                        bytesPerRow: 0, space: CGColorSpace(name: CGColorSpace.sRGB)!,
                        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    ctx.clear(canvas)
    // Only maskable web icons need an opaque bleed under the rounded corners.
    if maskable {
        let colors = [CGColor(red: 0.88, green: 0.46, blue: 0.34, alpha: 1),
                      CGColor(red: 0.77, green: 0.28, blue: 0.18, alpha: 1)]
        let fill = CGGradient(colorsSpace: ctx.colorSpace, colors: colors as CFArray, locations: nil)!
        ctx.drawLinearGradient(fill, start: CGPoint(x: 0, y: size), end: .zero, options: [])
    }
    ctx.interpolationQuality = .high
    ctx.draw(master, in: tile)
    guard let image = ctx.makeImage(),
          let dst = CGImageDestinationCreateWithURL(output as CFURL, "public.png" as CFString, 1, nil) else {
        fatalError("Cannot create \(output.path)")
    }
    CGImageDestinationAddImage(dst, image, nil)
    guard CGImageDestinationFinalize(dst) else { fatalError("Cannot save \(output.path)") }
}

// At 16 pt keep an extra pixel of detail. At Dock sizes use the same
// 824/1024 live area as the reference bundle, with a transparent perimeter.
for points in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let name = "icon_\(points)x\(points)" + (scale == 2 ? "@2x" : "") + ".png"
        let padding = points == 16 ? scale : Int((Double(points * scale) * 100 / 1024).rounded())
        render(iconset.appendingPathComponent(name), points * scale, inset: padding)
    }
}
for size in [192, 512] {
    render(web.appendingPathComponent("icon-\(size).png"), size)
}
render(web.appendingPathComponent("icon-maskable-512.png"), 512, maskable: true)
