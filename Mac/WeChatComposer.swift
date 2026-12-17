import AppKit
import ScreenCaptureKit

/// WeChat's custom chat view can expose only a window and its title-bar buttons.
struct WeChatComposer {
    let window: SCWindow
    let point: CGPoint
    let size: CGSize
    let title: String
    private let header: [UInt8]

    @MainActor
    init?(window: SCWindow, point: CGPoint, frame: FrameContext) async throws {
        guard window.owningApplication?.bundleIdentifier.lowercased() == "com.tencent.xinwechat",
              point.x > 0.34, point.y > 0.60, point.y < 0.97 else { return nil }
        self.window = window
        self.point = point
        size = frame.bounds.size
        title = frame.windowTitle ?? ""
        header = try await Self.headerPixels(window)
    }

    @MainActor
    func matches(_ frame: FrameContext) async throws -> Bool {
        guard window.windowID == frame.window, window.owningApplication?.processID == frame.pid,
              size == frame.bounds.size, title == frame.windowTitle else { return false }
        let current = try await Self.headerPixels(window)
        // A changed chat title must invalidate a saved click, including in a
        // client whose native window title is always just “WeChat”.
        return zip(current,header).filter { abs(Int($0.0)-Int($0.1)) > 16 }.count <= 5
    }

    @MainActor
    private static func headerPixels(_ window: SCWindow) async throws -> [UInt8] {
        let size = window.frame.size
        let source = CGRect(x:size.width*0.34,y:3,width:size.width*0.48,height:min(54,size.height*0.1))
        let image = try await WindowPixels.crop(window,source:source,output:CGSize(width:144,height:20))
        return try WindowPixels.gray(image,width:144,height:20)
    }
}

enum WindowPixels {
    @MainActor
    static func isTransparent(_ window: SCWindow, at point: CGPoint) async throws -> Bool {
        let side = 5
        let local = CGRect(x: floor(point.x - window.frame.minX) - 2,
                           y: floor(point.y - window.frame.minY) - 2, width: CGFloat(side), height: CGFloat(side))
        guard CGRect(origin: .zero, size: window.frame.size).contains(local) else { return false }
        let config = SCStreamConfiguration()
        config.ignoreShadowsSingleWindow = true
        config.ignoreGlobalClipSingleWindow = true
        config.showsCursor = false
        config.shouldBeOpaque = false
        config.backgroundColor = CGColor.clear
        config.sourceRect = local
        config.width = side
        config.height = side
        let image = try await SCScreenshotManager.captureImage(contentFilter: SCContentFilter(desktopIndependentWindow: window),
                                                               configuration: config)
        guard image.width == side, image.height == side else { return false }
        var rgba = [UInt8](repeating: 0, count: side * side * 4)
        let drawn = rgba.withUnsafeMutableBytes { bytes in
            guard let ctx = CGContext(data: bytes.baseAddress, width: side, height: side, bitsPerComponent: 8,
                                      bytesPerRow: side * 4, space: CGColorSpaceCreateDeviceRGB(),
                                      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue) else { return false }
            ctx.draw(image, in: CGRect(x: 0, y: 0, width: side, height: side))
            return true
        }
        return drawn && stride(from: 3, to: rgba.count, by: 4).allSatisfy { rgba[$0] == 0 }
    }

    @MainActor
    static func crop(_ window: SCWindow, source: CGRect, output: CGSize) async throws -> CGImage {
        let config = SCStreamConfiguration()
        config.ignoreShadowsSingleWindow = true
        config.showsCursor = false
        let scale = min(2,max(output.width/source.width,output.height/source.height))
        config.width = max(1,Int(window.frame.width*scale))
        config.height = max(1,Int(window.frame.height*scale))
        let frame = try await SCScreenshotManager.captureImage(contentFilter:SCContentFilter(desktopIndependentWindow:window), configuration:config)
        let rect = source.applying(CGAffineTransform(scaleX:CGFloat(frame.width)/window.frame.width,
                                                     y:CGFloat(frame.height)/window.frame.height)).integral
        guard let region = frame.cropping(to:rect) else { throw LinkError("暂时无法读取目标窗口。") }
        return region
    }

    static func gray(_ image: CGImage, width: Int, height: Int) throws -> [UInt8] {
        var bytes = [UInt8](repeating:0,count:width*height)
        let success = bytes.withUnsafeMutableBytes { buffer in
            guard let context = CGContext(data:buffer.baseAddress,width:width,height:height,bitsPerComponent:8,bytesPerRow:width,
                                          space:CGColorSpaceCreateDeviceGray(),bitmapInfo:CGImageAlphaInfo.none.rawValue) else { return false }
            context.draw(image,in:CGRect(x:0,y:0,width:width,height:height))
            return true
        }
        guard success else { throw LinkError("暂时无法核对窗口画面。") }
        return bytes
    }

}
