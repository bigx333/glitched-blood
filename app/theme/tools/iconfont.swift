// Builds fonts/NovaIcons.ttf from icons/*.svg: one glyph per icon from U+E000, in file name order,
// each filling an em square. Drawing the brand marks and line icons as text lets them take any
// size and color and follow hover, which images cannot do in pkg/ui.
//   swift app/theme/tools/iconfont.swift app/theme/icons app/theme/fonts/NovaIcons.ttf
import CoreGraphics
import Foundation

let dir = CommandLine.arguments[1], out = CommandLine.arguments[2]
let em: CGFloat = 2048

// ---- SVG ----

struct Style { var fill = true, stroke = false, width: CGFloat = 1, cap = CGLineCap.butt, join = CGLineJoin.miter, evenOdd = false }

func numbers(_ s: String) -> [CGFloat] { s.split { " ,\n\t".contains($0) }.compactMap { Double($0).map { CGFloat($0) } } }

func pathOf(_ d: String) -> CGPath {
    let p = CGMutablePath(); let c = Array(d.utf8); var i = 0
    var cmd: UInt8 = 0, cur = CGPoint.zero, start = CGPoint.zero, ctrl = CGPoint.zero, last: UInt8 = 0
    func skip() { while i < c.count, [32, 44, 10, 9, 13].contains(c[i]) { i += 1 } }
    func num() -> CGFloat {
        skip(); let b = i; var dot = false, exp = false
        if i < c.count, c[i] == 45 || c[i] == 43 { i += 1 }
        while i < c.count {
            if c[i] >= 48 && c[i] <= 57 { i += 1 }
            else if c[i] == 46 && !dot && !exp { dot = true; i += 1 }
            else if (c[i] == 101 || c[i] == 69) && !exp { exp = true; i += 1; if c[i] == 45 || c[i] == 43 { i += 1 } }
            else { break }
        }
        return CGFloat(Double(String(decoding: c[b..<i], as: UTF8.self))!)
    }
    func flag() -> Bool { skip(); i += 1; return c[i - 1] == 49 }
    func arc(_ rx0: CGFloat, _ ry0: CGFloat, _ rot: CGFloat, _ large: Bool, _ sweep: Bool, _ to: CGPoint) {
        var rx = abs(rx0), ry = abs(ry0)
        if rx == 0 || ry == 0 { p.addLine(to: to); return }
        let f = rot * .pi / 180, cs = cos(f), sn = sin(f)
        let hx = (cur.x - to.x) / 2, hy = (cur.y - to.y) / 2
        let x1 = cs * hx + sn * hy, y1 = -sn * hx + cs * hy
        let l = x1 * x1 / (rx * rx) + y1 * y1 / (ry * ry)
        if l > 1 { rx *= sqrt(l); ry *= sqrt(l) }
        let q = max(0, (rx * rx * ry * ry - rx * rx * y1 * y1 - ry * ry * x1 * x1) / (rx * rx * y1 * y1 + ry * ry * x1 * x1))
        let k = (large == sweep ? -1 : 1) * sqrt(q)
        let cx1 = k * rx * y1 / ry, cy1 = -k * ry * x1 / rx
        let a0 = atan2((y1 - cy1) / ry, (x1 - cx1) / rx); var da = atan2((-y1 - cy1) / ry, (-x1 - cx1) / rx) - a0
        if sweep && da < 0 { da += 2 * .pi }; if !sweep && da > 0 { da -= 2 * .pi }
        let t = CGAffineTransform(a: cs * rx, b: sn * rx, c: -sn * ry, d: cs * ry, tx: cs * cx1 - sn * cy1 + (cur.x + to.x) / 2, ty: sn * cx1 + cs * cy1 + (cur.y + to.y) / 2)
        p.addRelativeArc(center: .zero, radius: 1, startAngle: a0, delta: da, transform: t)
    }
    while true {
        skip(); if i >= c.count { break }
        if (c[i] >= 65 && c[i] <= 90) || (c[i] >= 97 && c[i] <= 122) { cmd = c[i]; i += 1 }
        let rel = cmd >= 97, u = rel ? cmd - 32 : cmd
        func pt() -> CGPoint { let x = num(), y = num(); return rel ? CGPoint(x: cur.x + x, y: cur.y + y) : CGPoint(x: x, y: y) }
        switch u {
        case 77: cur = pt(); start = cur; p.move(to: cur); cmd = rel ? 108 : 76
        case 76: cur = pt(); p.addLine(to: cur)
        case 72: let x = num(); cur.x = rel ? cur.x + x : x; p.addLine(to: cur)
        case 86: let y = num(); cur.y = rel ? cur.y + y : y; p.addLine(to: cur)
        case 67: let a = pt(), b = pt(), e = pt(); p.addCurve(to: e, control1: a, control2: b); ctrl = b; cur = e
        case 83:
            let a = last == 67 || last == 83 ? CGPoint(x: 2 * cur.x - ctrl.x, y: 2 * cur.y - ctrl.y) : cur
            let b = pt(), e = pt(); p.addCurve(to: e, control1: a, control2: b); ctrl = b; cur = e
        case 81: let a = pt(), e = pt(); p.addQuadCurve(to: e, control: a); ctrl = a; cur = e
        case 65: let rx = num(), ry = num(), r = num(), l = flag(), s = flag(); let e = pt(); arc(rx, ry, r, l, s, e); cur = e
        case 90: p.closeSubpath(); cur = start
        default: fatalError("path command \(cmd)")
        }
        last = u
    }
    return p
}

class Loader: NSObject, XMLParserDelegate {
    var stack = [Style()], box = CGRect(x: 0, y: 0, width: 24, height: 24)
    let result = CGMutablePath()
    func parser(_ x: XMLParser, didStartElement e: String, namespaceURI: String?, qualifiedName: String?, attributes a: [String: String]) {
        var s = stack.last!
        if let f = a["fill"] { s.fill = f != "none" }
        if let f = a["stroke"] { s.stroke = f != "none" }
        if let w = a["stroke-width"] { s.width = CGFloat(Double(w)!) }
        if let c = a["stroke-linecap"] { s.cap = c == "round" ? .round : c == "square" ? .square : .butt }
        if let j = a["stroke-linejoin"] { s.join = j == "round" ? .round : j == "bevel" ? .bevel : .miter }
        if let r = a["fill-rule"] { s.evenOdd = r == "evenodd" }
        stack.append(s)
        if e == "svg", let v = a["viewBox"].map(numbers) { box = CGRect(x: v[0], y: v[1], width: v[2], height: v[3]) }
        func n(_ k: String) -> CGFloat { CGFloat(Double(a[k] ?? "0")!) }
        var p: CGPath?
        switch e {
        case "path": p = pathOf(a["d"]!)
        case "circle": p = CGPath(ellipseIn: CGRect(x: n("cx") - n("r"), y: n("cy") - n("r"), width: 2 * n("r"), height: 2 * n("r")), transform: nil)
        case "svg", "g": break
        default: fatalError("element \(e)")
        }
        guard let shape = p else { return }
        if s.fill { result.addPath(shape.normalized(using: s.evenOdd ? .evenOdd : .winding)) }
        if s.stroke { result.addPath(shape.copy(strokingWithWidth: s.width, lineCap: s.cap, lineJoin: s.join, miterLimit: 4).normalized(using: .winding)) }
    }
    func parser(_ x: XMLParser, didEndElement e: String, namespaceURI: String?, qualifiedName: String?) { stack.removeLast() }
}

// ---- TrueType ----

struct P { var x: Int16, y: Int16, on: Bool }

func contours(_ path: CGPath) -> [[P]] {
    var all: [[P]] = [], one: [P] = [], cur = CGPoint.zero
    func r(_ p: CGPoint, _ on: Bool) -> P { P(x: Int16(p.x.rounded()), y: Int16(p.y.rounded()), on: on) }
    func end() {
        if one.count > 1, one[0].x == one[one.count - 1].x, one[0].y == one[one.count - 1].y, one[one.count - 1].on { one.removeLast() }
        if one.count > 2 { all.append(one) }
        one = []
    }
    path.applyWithBlock { e in
        let q = e.pointee.points
        switch e.pointee.type {
        case .moveToPoint: end(); cur = q[0]; one.append(r(cur, true))
        case .addLineToPoint: cur = q[0]; one.append(r(cur, true))
        case .addQuadCurveToPoint: one.append(r(q[0], false)); cur = q[1]; one.append(r(cur, true))
        case .addCurveToPoint:
            // Eight quadratics follow a cubic to well under a unit.
            let a = cur, b = q[0], c = q[1], d = q[2], n = 8
            func at(_ t: CGFloat) -> CGPoint { let s = 1 - t; let w = (s * s * s, 3 * s * s * t, 3 * s * t * t, t * t * t); return CGPoint(x: a.x * w.0 + b.x * w.1 + c.x * w.2 + d.x * w.3, y: a.y * w.0 + b.y * w.1 + c.y * w.2 + d.y * w.3) }
            for i in 0..<n {
                let p0 = at(CGFloat(i) / CGFloat(n)), m = at((CGFloat(i) + 0.5) / CGFloat(n)), p1 = at(CGFloat(i + 1) / CGFloat(n))
                one.append(r(CGPoint(x: 2 * m.x - (p0.x + p1.x) / 2, y: 2 * m.y - (p0.y + p1.y) / 2), false)); one.append(r(p1, true))
            }
            cur = d
        case .closeSubpath: end()
        @unknown default: break
        }
    }
    end()
    return all
}

var data: [String: Data] = [:]
func be<T: FixedWidthInteger>(_ v: T) -> Data { withUnsafeBytes(of: v.bigEndian) { Data($0) } }
func cat(_ parts: [Data]) -> Data { parts.reduce(into: Data()) { $0 += $1 } }
let files = try FileManager.default.contentsOfDirectory(atPath: dir).filter { $0.hasSuffix(".svg") }.sorted()
var glyf = Data(), loca = be(UInt32(0)) + be(UInt32(0)), maxPoints = 0, maxContours = 0
for f in files {
    let l = Loader(), x = XMLParser(data: try Data(contentsOf: URL(fileURLWithPath: "\(dir)/\(f)")))
    x.delegate = l; precondition(x.parse(), f)
    // The view box is centered in the em square, y up from the baseline.
    let k = em / max(l.box.width, l.box.height)
    var t = CGAffineTransform(a: k, b: 0, c: 0, d: -k, tx: (em - l.box.width * k) / 2 - l.box.minX * k, ty: em - (em - l.box.height * k) / 2 + l.box.minY * k)
    let cs = contours(l.result.copy(using: &t)!), pts = cs.flatMap { $0 }
    maxPoints = max(maxPoints, pts.count); maxContours = max(maxContours, cs.count)
    let xs = pts.map { $0.x }, ys = pts.map { $0.y }
    var g = cat([be(Int16(cs.count)), be(xs.min()!), be(ys.min()!), be(xs.max()!), be(ys.max()!)])
    var n = -1; for c in cs { n += c.count; g += be(UInt16(n)) }
    g += be(UInt16(0)); for p in pts { g.append(p.on ? 1 : 0) }
    var px: Int16 = 0; for p in pts { g += be(p.x - px); px = p.x }
    var py: Int16 = 0; for p in pts { g += be(p.y - py); py = p.y }
    while g.count % 4 != 0 { g.append(0) }
    glyf += g; loca += be(UInt32(glyf.count))
}
let count = files.count + 1
data["glyf"] = glyf; data["loca"] = loca
data["head"] = cat([be(UInt32(0x10000)), be(UInt32(0x10000)), be(UInt32(0)), be(UInt32(0x5F0F3CF5)), be(UInt16(3)), be(UInt16(em)), be(UInt64(0)), be(UInt64(0)), be(Int16(0)), be(Int16(0)), be(Int16(em)), be(Int16(em)), be(UInt16(0)), be(UInt16(8)), be(Int16(2)), be(Int16(1)), be(Int16(0))])
data["hhea"] = cat([be(UInt32(0x10000)), be(Int16(em)), be(Int16(0)), be(Int16(0)), be(UInt16(em)), be(Int16(0)), be(Int16(0)), be(Int16(em)), be(Int16(1)), be(Int16(0)), be(Int16(0)), Data(count: 8), be(Int16(0)), be(UInt16(count))])
data["maxp"] = cat([be(UInt32(0x10000)), be(UInt16(count)), be(UInt16(maxPoints)), be(UInt16(maxContours)), be(UInt16(0)), be(UInt16(0)), be(UInt16(2)), Data(count: 16)])
var hmtx = Data(); for _ in 0..<count { hmtx += be(UInt16(em)) + be(Int16(0)) }; data["hmtx"] = hmtx
let last = UInt16(0xE000 + files.count - 1)
let sub = cat([be(UInt16(4)), be(UInt16(32)), be(UInt16(0)), be(UInt16(4)), be(UInt16(4)), be(UInt16(1)), be(UInt16(0)), be(last), be(UInt16(0xFFFF)), be(UInt16(0)), be(UInt16(0xE000)), be(UInt16(0xFFFF)), be(UInt16(bitPattern: Int16(truncatingIfNeeded: 1 - 0xE000))), be(UInt16(1)), be(UInt16(0)), be(UInt16(0))])
data["cmap"] = cat([be(UInt16(0)), be(UInt16(1)), be(UInt16(3)), be(UInt16(1)), be(UInt32(12)), sub])
data["post"] = be(UInt32(0x30000)) + Data(count: 28)
let names: [(UInt16, String)] = [(1, "Nova Icons"), (2, "Regular"), (3, "NovaIcons-Regular"), (4, "Nova Icons"), (5, "Version 1.0"), (6, "NovaIcons-Regular")]
var recs = Data(), strs = Data()
for (id, s) in names { let u = s.data(using: .utf16BigEndian)!; recs += cat([be(UInt16(3)), be(UInt16(1)), be(UInt16(0x409)), be(id), be(UInt16(u.count)), be(UInt16(strs.count))]); strs += u }
data["name"] = cat([be(UInt16(0)), be(UInt16(names.count)), be(UInt16(6 + recs.count)), recs, strs])
var os2 = cat([be(UInt16(4)), be(Int16(em)), be(UInt16(400)), be(UInt16(5)), be(UInt16(0)), Data(count: 20), be(Int16(0)), Data(count: 10), Data(count: 16), Data("NOVA".utf8)])
os2 += cat([be(UInt16(0x40)), be(UInt16(0xE000)), be(last), be(Int16(em)), be(Int16(0)), be(Int16(0)), be(UInt16(em)), be(UInt16(0)), Data(count: 8), be(Int16(em / 2)), be(Int16(em)), be(UInt16(0)), be(UInt16(32)), be(UInt16(1))])
data["OS/2"] = os2
func sum(_ d: Data) -> UInt32 { var d = d; while d.count % 4 != 0 { d.append(0) }; var s: UInt32 = 0; for i in stride(from: 0, to: d.count, by: 4) { var w: UInt32 = 0; for k in 0..<4 { w = w << 8 | UInt32(d[i + k]) }; s = s &+ w }; return s }
let tags = data.keys.sorted { Array($0.utf8).lexicographicallyPrecedes(Array($1.utf8)) }
var e = 0; while (1 << (e + 1)) <= tags.count { e += 1 }
var font = be(UInt32(0x10000)) + be(UInt16(tags.count)) + be(UInt16(16 << e)) + be(UInt16(e)) + be(UInt16(tags.count * 16 - 16 << e)), body = Data(), headAt = 0
let base = 12 + 16 * tags.count
for t in tags { let d = data[t]!; if t == "head" { headAt = base + body.count }; font += Data(t.utf8) + be(sum(d)) + be(UInt32(base + body.count)) + be(UInt32(d.count)); body += d; while body.count % 4 != 0 { body.append(0) } }
font += body
let adjust = be(UInt32(0xB1B0AFBA) &- sum(font)); font.replaceSubrange(headAt + 8..<headAt + 12, with: adjust)
try font.write(to: URL(fileURLWithPath: out))
print(files.enumerated().map { String(format: "%04X ", 0xE000 + $0.offset) + $0.element }.joined(separator: "\n"))
