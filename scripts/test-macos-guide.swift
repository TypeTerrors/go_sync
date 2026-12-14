// Run from the repository root with the unzipped media guide and the app's text guide.
// swift scripts/test-macos-guide.swift /path/to/GoSync/index.html /path/to/Walkthroughs.html
import AppKit
import WebKit

struct Entry: Decodable {
    let build: String
    let pixels: [Int]
}

func fail(_ message: String) -> Never {
    FileHandle.standardError.write(Data(("FAIL " + message + "\n").utf8))
    exit(1)
}

func wait(_ label: String, _ condition: () -> Bool) {
    let deadline = Date().addingTimeInterval(10)
    while !condition() {
        if Date() >= deadline { fail(label) }
        RunLoop.main.run(until: Date().addingTimeInterval(0.02))
    }
}

@MainActor
func check(_ path: String, media: Bool, expected: [String: Entry]) {
    let file = URL(fileURLWithPath: path).resolvingSymlinksInPath()
    guard FileManager.default.isReadableFile(atPath: file.path) else { fail("missing \(file.lastPathComponent)") }
    let config = WKWebViewConfiguration()
    config.websiteDataStore = .nonPersistent()
    let browser = WKWebView(frame: NSRect(x: 0, y: 0, width: 1260, height: 970), configuration: config)
    let window = NSWindow(contentRect: browser.bounds, styleMask: .borderless, backing: .buffered, defer: false)
    window.isReleasedWhenClosed = false
    window.contentView = browser
    defer { window.close() }
    func js(_ expression: String) -> Any? {
        var done = false
        var value: Any?
        browser.evaluateJavaScript(expression) { result, error in
            if let error = error { fail("\(expression) \(error.localizedDescription)") }
            value = result
            done = true
        }
        wait("JavaScript timed out") { done }
        return value
    }
    func expect(_ condition: String) {
        wait(condition) { js("Boolean(\(condition))") as? Bool == true }
    }
    func follow(_ key: String) {
        _ = js("location.hash = '\(key)'")
        expect("document.querySelector('article:not([hidden])').id === '\(key)' && document.querySelector('nav a[aria-current]').hash === '#\(key)'")
        expect("document.documentElement.scrollWidth <= innerWidth")
    }
    func play(_ key: String) {
        let image = "document.querySelector('#\(key) img')"
        guard let dims = expected[key]?.pixels, dims.count == 2 else { fail("missing dimensions for \(key)") }
        let ready = "\(image).complete && \(image).naturalWidth === \(dims[0]) && \(image).naturalHeight === \(dims[1])"
        expect("\(image).src.endsWith('/\(key).png') && \(ready)")
        _ = js("document.querySelector('#\(key) .play').click()")
        expect("\(image).src.endsWith('/\(key).gif') && \(ready)")
        _ = js("\(image).click()")
        expect("\(image).src.endsWith('/\(key).png') && \(ready)")
    }
    browser.loadFileURL(file, allowingReadAccessTo: file.deletingLastPathComponent())
    wait("opening \(file.lastPathComponent)") { !browser.isLoading }
    expect("document.documentElement.classList.contains('ready')")
    guard let articles = js("Array.from(document.querySelectorAll('article'), a => a.id)") as? [String],
          let links = js("Array.from(document.querySelectorAll('nav a'), a => a.hash.slice(1))") as? [String],
          Set(articles) == Set(expected.keys), articles.count == expected.count, links == articles else {
        fail("the navigation and articles must match the recording manifest")
    }
    let stamps = js("Array.from(document.querySelectorAll('article footer'), f => f.textContent)") as? [String]
    guard stamps == articles.map({ "Recorded with " + expected[$0]!.build }) else {
        fail("recorded build stamps differ from the manifest")
    }
    expect("document.images.length === \(media ? articles.count : 0)")
    expect("innerWidth >= 1200 && !document.getElementById('a32').hidden")
    _ = js("document.dispatchEvent(new KeyboardEvent('keydown', {key:'/'}))")
    expect("document.activeElement.id === 'search'")
    _ = js("document.activeElement.value='E03 macOS'; document.activeElement.dispatchEvent(new Event('input'))")
    expect("document.querySelector('nav a:not([hidden])').hash === '#e03-macos'")
    _ = js("document.activeElement.dispatchEvent(new KeyboardEvent('keydown', {key:'Enter', bubbles:true}))")
    expect("location.hash === '#e03-macos' && !document.getElementById('e03-macos').hidden")
    _ = js("document.dispatchEvent(new KeyboardEvent('keydown', {key:'Escape'}))")
    expect("!document.querySelector('nav a[hidden]')")
    let native = articles.filter { $0.hasSuffix("-macos") }
    let setup = ["a08", "a09", "a10", "a11", "a22", "a36", "a37", "a38", "a39", "a40"]
    let yolo = ["a44", "a45", "d52", "d53"]
    for key in yolo {
        expect("document.querySelector('nav details:nth-child(2) a[href=\"#\(key)\"]') !== null")
    }
    let visits = native + setup + yolo + ["a13", "d44", "d47"]
    for key in visits {
        follow(key)
        if media {
            expect("document.querySelector('#\(key) img').clientWidth >= 810")
            play(key)
        }
    }
    window.setContentSize(NSSize(width: 390, height: 820))
    expect("innerWidth <= 400 && !document.getElementById('browse').open")
    let phone = yolo + ["a13", "e03-macos", "e08-macos", "e46-macos"]
    for key in phone {
        follow(key)
        if media { play(key) }
    }
    _ = js("history.back()")
    expect("location.hash === '#e08-macos' && !document.getElementById('e08-macos').hidden")
    expect("performance.getEntriesByType('resource').every(e => e.name.startsWith('file:') || e.name.startsWith('data:'))")
    let playback = media ? ", \(visits.count + phone.count) GIF start/stop checks" : ""
    print("PASS \(file.lastPathComponent) — \(articles.count) guides, \(native.count) Mac variants, search and history, two widths\(playback)")
}

guard CommandLine.arguments.count == 3 else { fail("expected the extracted index.html and bundled Walkthroughs.html") }
let manifest = URL(fileURLWithPath: "docs/demo/walkthroughs.json")
guard let data = try? Data(contentsOf: manifest),
      let expected = try? JSONDecoder().decode([String: Entry].self, from: data) else {
    fail("run from the repository root with a valid manifest")
}
MainActor.assumeIsolated {
    _ = NSApplication.shared
    check(CommandLine.arguments[1], media: true, expected: expected)
    check(CommandLine.arguments[2], media: false, expected: expected)
}
