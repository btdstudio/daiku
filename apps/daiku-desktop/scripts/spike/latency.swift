// SPIKE: keystroke-to-screen latency (N1) without Typometer or Java.
//
// Types "m" into the frontmost window, waits for the pixels at the cursor to
// change, records the time, then deletes it. The time runs from posting the key
// event to the display time of the first captured frame that differs. Capture is
// at the display's refresh rate, so one sample is only that precise. Compare
// terminals by percentiles over many samples.
//
// Usage: see latency.sh.

import AppKit
import CoreMedia
import ScreenCaptureKit

let keyM: CGKeyCode = 46
let keyDelete: CGKeyCode = 51

func die(_ message: String) -> Never {
    FileHandle.standardError.write(Data("error: \(message)\n".utf8))
    exit(1)
}

var timebase = mach_timebase_info_data_t()
mach_timebase_info(&timebase)

func milliseconds(from start: UInt64, to end: UInt64) -> Double {
    Double(end - start) * Double(timebase.numer) / Double(timebase.denom) / 1e6
}

// MARK: - Arguments

var samples = 300
var label = "run"
var csvPath: String?
var delay = 5
var args = Array(CommandLine.arguments.dropFirst())
while !args.isEmpty {
    let flag = args.removeFirst()
    if flag == "-h" || flag == "--help" {
        print("usage: latency [--samples N] [--label NAME] [--csv FILE] [--delay SECONDS]")
        exit(0)
    }
    guard !args.isEmpty else { die("\(flag) needs a value") }
    let value = args.removeFirst()
    switch flag {
    case "--samples":
        guard let n = Int(value), n > 0 else { die("--samples needs a positive number") }
        samples = n
    case "--label": label = value
    case "--csv": csvPath = value
    case "--delay":
        guard let n = Int(value), n >= 0 else { die("--delay needs a number") }
        delay = n
    default: die("unknown option \(flag)")
    }
}

// MARK: - Frames

/// A rectangle in captured pixels.
struct Region {
    var x, y, width, height: Int
}

struct Image {
    var width, height: Int
    var bytes: [UInt8]  // BGRA, no row padding

    func crop(_ r: Region) -> Image {
        var out = [UInt8]()
        out.reserveCapacity(r.width * r.height * 4)
        for row in r.y..<(r.y + r.height) {
            let start = (row * width + r.x) * 4
            out.append(contentsOf: bytes[start..<(start + r.width * 4)])
        }
        return Image(width: r.width, height: r.height, bytes: out)
    }

    /// Pixels that differ clearly from `other`, and their bounding box.
    func difference(_ other: Image) -> (count: Int, box: Region?) {
        var count = 0
        var minX = width, minY = height, maxX = -1, maxY = -1
        for i in 0..<(width * height) {
            let o = i * 4
            if abs(Int(bytes[o]) - Int(other.bytes[o])) > 24
                || abs(Int(bytes[o + 1]) - Int(other.bytes[o + 1])) > 24
                || abs(Int(bytes[o + 2]) - Int(other.bytes[o + 2])) > 24
            {
                count += 1
                let x = i % width, y = i / width
                minX = min(minX, x)
                maxX = max(maxX, x)
                minY = min(minY, y)
                maxY = max(maxY, y)
            }
        }
        if count == 0 { return (0, nil) }
        return (count, Region(x: minX, y: minY, width: maxX - minX + 1, height: maxY - minY + 1))
    }

    func differs(_ other: Image) -> Bool { difference(other).count >= 4 }
}

final class Watcher: NSObject, SCStreamOutput, SCStreamDelegate {
    private let lock = NSCondition()
    private var region: Region?
    private var latest: Image?
    private var armed: (since: UInt64, baseline: Image)?
    private var changedAt: UInt64?
    private var changes = 0
    private var log: [(shown: UInt64, pixels: Int, box: Region?)] = []

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        die("screen capture stopped: \(error.localizedDescription)")
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer buffer: CMSampleBuffer, of type: SCStreamOutputType) {
        guard type == .screen,
            let info = (CMSampleBufferGetSampleAttachmentsArray(buffer, createIfNecessary: false)
                as? [[SCStreamFrameInfo: Any]])?.first,
            let raw = info[.status] as? Int, SCFrameStatus(rawValue: raw) == .complete,
            let shown = (info[.displayTime] as? NSNumber)?.uint64Value,
            let pixels = CMSampleBufferGetImageBuffer(buffer)
        else { return }

        lock.lock()
        let wanted = region
        lock.unlock()

        CVPixelBufferLockBaseAddress(pixels, .readOnly)
        defer { CVPixelBufferUnlockBaseAddress(pixels, .readOnly) }
        guard let base = CVPixelBufferGetBaseAddress(pixels) else { return }
        let stride = CVPixelBufferGetBytesPerRow(pixels)
        let r = wanted
            ?? Region(x: 0, y: 0, width: CVPixelBufferGetWidth(pixels), height: CVPixelBufferGetHeight(pixels))
        var bytes = [UInt8](repeating: 0, count: r.width * r.height * 4)
        bytes.withUnsafeMutableBytes { out in
            for row in 0..<r.height {
                memcpy(
                    out.baseAddress! + row * r.width * 4,
                    base + (r.y + row) * stride + r.x * 4,
                    r.width * 4)
            }
        }
        let image = Image(width: r.width, height: r.height, bytes: bytes)

        lock.lock()
        defer { lock.unlock() }
        // The region changed while this frame was being copied: drop it.
        if (wanted == nil) != (region == nil) { return }
        if let previous = latest, previous.width == image.width, previous.differs(image) {
            changes += 1
            let d = previous.difference(image)
            log.append((shown, d.count, d.box))
        }
        latest = image
        if let a = armed, changedAt == nil, shown >= a.since, image.differs(a.baseline) {
            changedAt = shown
        }
        lock.broadcast()
    }

    func watch(_ r: Region) {
        lock.lock()
        if let full = latest { latest = full.crop(r) }
        region = r
        changes = 0
        log = []
        lock.unlock()
    }

    var current: Image? {
        lock.lock()
        defer { lock.unlock() }
        return latest
    }

    var changeLog: [(shown: UInt64, pixels: Int, box: Region?)] {
        lock.lock()
        defer { lock.unlock() }
        return log
    }

    var changeCount: Int {
        lock.lock()
        defer { lock.unlock() }
        return changes
    }

    func arm(since: UInt64, baseline: Image) {
        lock.lock()
        armed = (since, baseline)
        changedAt = nil
        lock.unlock()
    }

    func waitForChange(timeout: Double) -> UInt64? {
        let deadline = Date(timeIntervalSinceNow: timeout)
        lock.lock()
        defer {
            armed = nil
            lock.unlock()
        }
        while changedAt == nil {
            if !lock.wait(until: deadline) { break }
        }
        return changedAt
    }

    /// Waits until the watched pixels match `image` again.
    func waitFor(_ image: Image, timeout: Double) -> Bool {
        let deadline = Date(timeIntervalSinceNow: timeout)
        lock.lock()
        defer { lock.unlock() }
        while latest.map({ $0.differs(image) }) ?? true {
            if !lock.wait(until: deadline) { return false }
        }
        return true
    }
}

/// Writes `image` (BGRA) as a PNG, scaled up so a small crop can be looked at.
func writePNG(_ image: Image, to path: String, scale: Int = 8) {
    let w = image.width * scale, h = image.height * scale
    guard let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: w, pixelsHigh: h, bitsPerSample: 8,
        samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: w * 4, bitsPerPixel: 32),
        let data = rep.bitmapData
    else { return }
    for y in 0..<h {
        for x in 0..<w {
            let i = ((y / scale) * image.width + (x / scale)) * 4
            let o = (y * w + x) * 4
            data[o] = image.bytes[i + 2]
            data[o + 1] = image.bytes[i + 1]
            data[o + 2] = image.bytes[i]
            data[o + 3] = 255
        }
    }
    if let png = rep.representation(using: .png, properties: [:]) {
        try? png.write(to: URL(fileURLWithPath: path))
    }
}

// MARK: - Windows and keys

struct Window {
    var id: CGWindowID
    var owner: String
    var bounds: CGRect
}

/// The frontmost ordinary window.
func frontWindow() -> Window? {
    let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID)
    for entry in (list as? [[String: Any]]) ?? [] {
        guard (entry[kCGWindowLayer as String] as? Int) == 0,
            let id = entry[kCGWindowNumber as String] as? CGWindowID,
            let dict = entry[kCGWindowBounds as String] as? NSDictionary,
            let bounds = CGRect(dictionaryRepresentation: dict),
            bounds.width > 100, bounds.height > 100
        else { continue }
        return Window(id: id, owner: entry[kCGWindowOwnerName as String] as? String ?? "?", bounds: bounds)
    }
    return nil
}

let events = CGEventSource(stateID: .hidSystemState)

/// Posts one key press, and returns the time just before the key went down.
@discardableResult
func press(_ key: CGKeyCode, into target: Window) -> UInt64 {
    // Never type into anything but the window that was measured at the start.
    guard frontWindow()?.id == target.id else { die("the target window lost focus, stopping") }
    guard let down = CGEvent(keyboardEventSource: events, virtualKey: key, keyDown: true),
        let up = CGEvent(keyboardEventSource: events, virtualKey: key, keyDown: false)
    else { die("could not create a key event") }
    down.flags = []
    up.flags = []
    let start = mach_absolute_time()
    down.post(tap: .cghidEventTap)
    usleep(8000)
    up.post(tap: .cghidEventTap)
    return start
}

// MARK: - Run

_ = NSApplication.shared

if !CGPreflightPostEventAccess() {
    _ = CGRequestPostEventAccess()
    die("allow this terminal under System Settings > Privacy & Security > Accessibility, then restart it")
}
if !CGPreflightScreenCaptureAccess() {
    _ = CGRequestScreenCaptureAccess()
    die("allow this terminal under System Settings > Privacy & Security > Screen Recording, then restart it")
}

print("Click the target window now. It must be running: printf '\\e[2 q'; cat >/dev/null")
for s in stride(from: delay, to: 0, by: -1) {
    print("  starting in \(s)...")
    sleep(1)
}
guard let target = frontWindow() else { die("no front window found") }
print("target: \(target.owner), \(Int(target.bounds.width))x\(Int(target.bounds.height)) points")

let watcher = Watcher()
let ready = DispatchSemaphore(value: 0)
var stream: SCStream?
var refresh = 60
Task.detached {
    do {
        let content = try await SCShareableContent.excludingDesktopWindows(false, onScreenWindowsOnly: true)
        let centre = CGPoint(x: target.bounds.midX, y: target.bounds.midY)
        guard let display = content.displays.first(where: { $0.frame.contains(centre) }) else {
            die("the target window is not on a display")
        }
        let visible = target.bounds.intersection(display.frame)
        let mode = CGDisplayCopyDisplayMode(display.displayID)
        let scale = mode.map { Double($0.pixelWidth) / Double($0.width) } ?? 2
        if let hz = mode?.refreshRate, hz > 0 { refresh = Int(hz.rounded()) }

        let config = SCStreamConfiguration()
        config.sourceRect = visible.offsetBy(dx: -display.frame.minX, dy: -display.frame.minY)
        config.width = Int(visible.width * scale)
        config.height = Int(visible.height * scale)
        config.pixelFormat = kCVPixelFormatType_32BGRA
        config.minimumFrameInterval = CMTime(value: 1, timescale: 240)
        config.queueDepth = 5
        config.showsCursor = false

        let s = SCStream(
            filter: SCContentFilter(display: display, excludingWindows: []),
            configuration: config, delegate: watcher)
        try s.addStreamOutput(watcher, type: .screen, sampleHandlerQueue: DispatchQueue(label: "frames", qos: .userInteractive))
        try await s.startCapture()
        stream = s
        ready.signal()
    } catch {
        die("screen capture failed: \(error.localizedDescription)")
    }
}
if ready.wait(timeout: .now() + 10) == .timedOut { die("screen capture did not start") }

// Calibrate: find the pixels that one typed character changes.
usleep(700_000)
guard let before = watcher.current else { die("no frame captured") }
press(keyM, into: target)
usleep(700_000)
guard let after = watcher.current else { die("no frame captured") }
press(keyDelete, into: target)
usleep(700_000)

let (count, found) = after.difference(before)
guard count >= 4, let box = found else { die("typing changed nothing on screen. Is the cursor in the terminal?") }
if box.width > 150 || box.height > 100 {
    die("typing changed a \(box.width)x\(box.height) pixel area. Something else is moving in the window.")
}
let pad = 2
let x = max(0, box.x - pad), y = max(0, box.y - pad)
let region = Region(
    x: x, y: y,
    width: min(before.width - x, box.width + 2 * pad),
    height: min(before.height - y, box.height + 2 * pad))
let rest = before.crop(region)
watcher.watch(region)
if !watcher.waitFor(rest, timeout: 2) { die("the screen did not return to its start after Delete") }

// A blinking cursor would be counted as a keystroke.
let quiet = watcher.changeCount
sleep(3)
if watcher.changeCount != quiet {
    let log = watcher.changeLog
    print("debug: \(log.count) changes in the watched \(region.width)x\(region.height) pixels during the 3 s check:")
    var prev: UInt64?
    for entry in log.prefix(12) {
        let gap = prev.map { String(format: "%.0f ms after the last", milliseconds(from: $0, to: entry.shown)) } ?? "first"
        let box = entry.box.map { "box \($0.width)x\($0.height) at \($0.x),\($0.y)" } ?? ""
        print("  \(entry.pixels) pixels differ, \(box), \(gap)")
        prev = entry.shown
    }
    let dir = NSTemporaryDirectory() + "daiku-latency-debug"
    try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
    writePNG(rest, to: dir + "/start.png")
    if let now = watcher.current { writePNG(now, to: dir + "/now.png") }
    print("debug: the region at the start and now are in \(dir)/start.png and now.png")
    die("the cursor area changes on its own. Turn off cursor blink: printf '\\e[2 q'")
}
print("calibrated: watching \(region.width)x\(region.height) pixels, \(refresh) Hz. Hands off the keyboard and mouse.")

var results: [Double] = []
var discarded = 0
while results.count < samples {
    // Random spacing, so key presses do not lock to the refresh cycle.
    usleep(useconds_t.random(in: 150_000...300_000))
    guard watcher.waitFor(rest, timeout: 2) else {
        die("the cursor area no longer matches its start (did the window scroll or move?)")
    }
    watcher.arm(since: mach_absolute_time(), baseline: rest)
    // A change between arming and the key press is noise.
    let start = press(keyM, into: target)
    if let shown = watcher.waitForChange(timeout: 1), shown > start {
        results.append(milliseconds(from: start, to: shown))
        if results.count % 50 == 0 { print("  \(results.count)/\(samples)") }
    } else {
        discarded += 1
        if discarded > max(10, samples / 10) { die("too many samples without a screen change") }
    }
    usleep(50_000)
    press(keyDelete, into: target)
}

let done = DispatchSemaphore(value: 0)
Task.detached {
    try? await stream?.stopCapture()
    done.signal()
}
_ = done.wait(timeout: .now() + 3)

let sorted = results.sorted()
/// Nearest rank, as in the spike's perf.ts.
func percentile(_ p: Double) -> Double {
    sorted[max(0, Int((p / 100 * Double(sorted.count)).rounded(.up)) - 1)]
}
let mean = results.reduce(0, +) / Double(results.count)
print(
    String(
        format: "\n%@: n=%d discarded=%d  p50=%.1f  p95=%.1f  p99=%.1f  mean=%.1f  min=%.1f  max=%.1f (ms, %d Hz)",
        label, results.count, discarded, percentile(50), percentile(95), percentile(99), mean,
        sorted.first!, sorted.last!, refresh))

if let path = csvPath {
    let csv = "ms\n" + results.map { String(format: "%.3f", $0) }.joined(separator: "\n") + "\n"
    do {
        try csv.write(toFile: path, atomically: true, encoding: .utf8)
        print("samples written to \(path)")
    } catch {
        die("could not write \(path): \(error.localizedDescription)")
    }
}
