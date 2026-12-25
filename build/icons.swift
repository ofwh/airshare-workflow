// Regenerate the five Alfred icons on macOS with swift build/icons.swift.
import AppKit

func color(_ rgb: Int) -> NSColor {
    NSColor(srgbRed: CGFloat(rgb >> 16) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
            blue: CGFloat(rgb & 255) / 255, alpha: 1)
}

func gradient(_ path: NSBezierPath, _ top: Int, _ bottom: Int) {
    NSGradient(starting: color(bottom), ending: color(top))!.draw(in: path, angle: 73)
}

func disk(_ radius: CGFloat) -> NSBezierPath {
    NSBezierPath(ovalIn: NSRect(x: 407-radius, y: 105-radius, width: radius*2, height: radius*2))
}

func stroke(_ points: [(CGFloat, CGFloat)], width: CGFloat = 16) {
    let p = NSBezierPath()
    p.lineCapStyle = .round
    p.lineJoinStyle = .round
    p.lineWidth = width
    for (i, xy) in points.enumerated() {
        let v = NSPoint(x: 407+xy.0, y: 105+xy.1)
        if i == 0 { p.move(to: v) } else { p.line(to: v) }
    }
    p.stroke()
}

func arrow(_ x: CGFloat, _ d: CGFloat, _ w: CGFloat) {
    stroke([(x,-46*d),(x,46*d)])
    stroke([(x-w,(46-w)*d),(x,46*d),(x+w,(46-w)*d)])
}

let mascot = NSImage(contentsOfFile: "build/cloud.png")!

func draw(_ kind: String) {
    NSGraphicsContext.current?.imageInterpolation = .high
    NSGraphicsContext.saveGraphicsState()
    let tile = NSBezierPath()
    tile.move(to: NSPoint(x: 158, y: 482))
    tile.line(to: NSPoint(x: 340, y: 482))
    tile.curve(to: NSPoint(x: 474, y: 348), controlPoint1: NSPoint(x: 429, y: 482), controlPoint2: NSPoint(x: 474, y: 438))
    tile.line(to: NSPoint(x: 474, y: 163))
    tile.curve(to: NSPoint(x: 340, y: 29), controlPoint1: NSPoint(x: 474, y: 74), controlPoint2: NSPoint(x: 429, y: 29))
    tile.line(to: NSPoint(x: 158, y: 29))
    tile.curve(to: NSPoint(x: 24, y: 163), controlPoint1: NSPoint(x: 69, y: 29), controlPoint2: NSPoint(x: 24, y: 74))
    tile.line(to: NSPoint(x: 24, y: 348))
    tile.curve(to: NSPoint(x: 158, y: 482), controlPoint1: NSPoint(x: 24, y: 438), controlPoint2: NSPoint(x: 69, y: 482))
    tile.close()
    tile.transform(using: AffineTransform(translationByX: 7, byY: 0))
    tile.addClip()
    mascot.draw(in: NSRect(x: 0, y: 0, width: 512, height: 512))
    NSGraphicsContext.restoreGraphicsState()
    if kind == "main" { return }

    NSGraphicsContext.saveGraphicsState()
    let transform = NSAffineTransform()
    transform.translateX(by: 359, yBy: 173)
    transform.scale(by: 0.59)
    transform.translateX(by: -407, yBy: -105)
    transform.concat()
    let shadow = NSShadow()
    shadow.shadowBlurRadius = 12
    shadow.shadowOffset = NSSize(width: 0, height: -5)
    shadow.shadowColor = color(0x236FA5).withAlphaComponent(0.19)
    NSGraphicsContext.saveGraphicsState()
    shadow.set()
    NSColor.white.setFill()
    disk(95).fill()
    NSGraphicsContext.restoreGraphicsState()
    gradient(disk(95), 0xFFFFFF, 0xC9EDFF)
    gradient(disk(87), 0x79D5FF, 0x3299ED)
    NSColor.white.setStroke()
    switch kind {
    case "upload": arrow(0,1,38)
    case "download": arrow(0,-1,38)
    case "file":
        stroke([(-37,50),(9,50),(37,22),(37,-50),(-37,-50),(-37,50)],width:13)
        stroke([(9,47),(9,20),(35,20)],width:11)
    default:
        stroke([(-23,40),(-41,40),(-41,-50),(41,-50),(41,40),(23,40)],width:12)
        let clip = NSBezierPath(roundedRect:NSRect(x:386,y:135,width:42,height:24),xRadius:8,yRadius:8)
        clip.lineWidth=11
        clip.stroke()
        stroke([(-18,6),(18,6)],width:10)
        stroke([(-18,-19),(8,-19)],width:10)
    }
    NSGraphicsContext.restoreGraphicsState()
}
for kind in ["main","upload","download","file","clipboard"] {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:512,pixelsHigh:512,
        bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,
        bytesPerRow:0,bitsPerPixel:0)!
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep:bitmap)
    draw(kind)
    let path = kind=="main" ? "workflow/icon.png" : "workflow/icons/\(kind).png"
    try bitmap.representation(using:.png,properties:[:])!.write(to:URL(fileURLWithPath:path))
}

// Alfred locates icons for Universal Actions by the object's UID.
let plist = NSDictionary(contentsOfFile: "workflow/info.plist")!
for node in plist["objects"] as! [[String: Any]] {
    guard node["type"] as? String == "alfred.workflow.trigger.action",
          let config = node["config"] as? [String: Any], let title = config["name"] as? String,
          let uid = node["uid"] as? String else { continue }
    let badge = title.lowercased().hasSuffix("as text") ? "clipboard" : "file"
    let data = try Data(contentsOf:URL(fileURLWithPath: "workflow/icons/\(badge).png"))
    try data.write(to:URL(fileURLWithPath: "workflow/\(uid).png"))
}
