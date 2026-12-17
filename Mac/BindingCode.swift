import AppKit
import CoreImage.CIFilterBuiltins

/// Draw the encoder's actual modules as black dots. All module centres,
/// finder proportions and five modules of clear margin remain intact.
enum BindingCode {
    static func image(_ message: String, mark: NSImage? = NSImage(named: "PulseMark")) -> CGImage? {
        let encoder = CIFilter.qrCodeGenerator()
        encoder.message = Data(message.utf8)
        encoder.correctionLevel = "H"
        guard let output = encoder.outputImage,
              let raw = CIContext().createCGImage(output, from: output.extent, format: .L8, colorSpace: CGColorSpaceCreateDeviceGray()),
              let data = raw.dataProvider?.data, let samples = CFDataGetBytePtr(data) else { return nil }
        func dark(_ x: Int, _ y: Int) -> Bool { samples[y * raw.bytesPerRow + x] < 128 }
        guard let edge = (0..<raw.width).first(where: { x in (0..<raw.height).contains { dark(x, $0) } }) else { return nil }
        let n = raw.width - 2 * edge
        let pitch = 12, side = (n + 10) * pitch
        guard let ctx = CGContext(data: nil, width: side, height: side, bitsPerComponent: 8, bytesPerRow: 0,
                                  space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return nil }
        let white = CGColor(gray: 1, alpha: 1), ink = CGColor(gray:0.035, alpha:1)
        ctx.setFillColor(white)
        ctx.fill(CGRect(x: 0, y: 0, width: side, height: side))
        ctx.translateBy(x: 0, y: CGFloat(side))
        ctx.scaleBy(x: CGFloat(pitch), y: -CGFloat(pitch))
        ctx.translateBy(x: 5, y: 5)
        func stroke(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ radius: CGFloat, _ color: CGColor) {
            ctx.setFillColor(color)
            ctx.addPath(CGPath(roundedRect: CGRect(x: x, y: y, width: w, height: h), cornerWidth: radius, cornerHeight: radius, transform: nil))
            ctx.fillPath()
        }
        func finder(_ x: Int, _ y: Int) -> Bool {
            (y < 7 && (x < 7 || x >= n - 7)) || (y >= n - 7 && x < 7)
        }
        for y in 0..<n {
            ctx.setFillColor(ink)
            for x in 0..<n where !finder(x,y) && dark(x + edge,y + edge) {
                ctx.fillEllipse(in:CGRect(x:CGFloat(x), y:CGFloat(y), width:1, height:1))
            }
        }
        for (x, y) in [(0, 0), (n - 7, 0), (0, n - 7)] {
            stroke(CGFloat(x), CGFloat(y), 7, 7, 1.55, ink)
            stroke(CGFloat(x + 1), CGFloat(y + 1), 5, 5, 0.96, white)
            stroke(CGFloat(x + 2), CGFloat(y + 2), 3, 3, 1.45, ink)
        }
        if let logo = mark?.cgImage(forProposedRect:nil, context:nil, hints:nil) {
            let center = CGFloat(n)/2
            stroke(center-4.5,center-4.5,9,9,2,white)
            ctx.translateBy(x:center,y:center)
            ctx.scaleBy(x:1,y:-1)
            ctx.draw(logo,in:CGRect(x:-4,y:-4,width:8,height:8))
        }
        return ctx.makeImage()
    }
}
