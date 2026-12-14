#!/usr/bin/env python3
"""Exercise a local walkthrough export in a disposable WebKitGTK display."""
import argparse
import json
import time
from pathlib import Path

import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
gi.require_version("WebKit2", "4.1")
from gi.repository import Gdk, GLib, Gtk, WebKit2


def wait_for(predicate, timeout=10):
    deadline = time.monotonic() + timeout
    while not predicate():
        if time.monotonic() >= deadline:
            raise TimeoutError("WebKit did not reach the expected screen")
        GLib.MainContext.default().iteration(False)
        time.sleep(0.01)


def test(page, screenshots):
    window = Gtk.Window()
    window.set_default_size(1260, 970)
    browser = WebKit2.WebView.new_with_context(WebKit2.WebContext.new_ephemeral())
    window.add(browser)
    window.show_all()
    requests = []
    browser.connect("resource-load-started", lambda _, resource, request: requests.append(request.get_uri()))

    def js(expression):
        reply = []
        browser.evaluate_javascript("JSON.stringify(" + expression + ")", -1, None, None, None,
                                    lambda view, result, _: reply.append(result), None)
        wait_for(lambda: reply)
        return json.loads(browser.evaluate_javascript_finish(reply[0]).to_string())

    def expect(condition):
        try:
            wait_for(lambda: js("Boolean(" + condition + ")"), 5)
        except TimeoutError:
            raise AssertionError(condition) from None

    def capture(name):
        if screenshots:
            # DOM state and image dimensions can change before GTK paints the
            # new frame. Let WebKit render and present it before reading pixels.
            presented = []
            GLib.timeout_add(250, lambda: presented.append(True))
            wait_for(lambda: presented)
            screen = window.get_window()
            image = Gdk.pixbuf_get_from_window(screen, 0, 0, screen.get_width(), screen.get_height())
            image.savev(str(screenshots / (name + ".png")), "png", [], [])

    browser.load_uri(page.as_uri())
    wait_for(lambda: not browser.is_loading())
    expect("document.documentElement.classList.contains('ready')")
    articles = js("Array.from(document.querySelectorAll('article'), page => page.id)")
    count = len(articles)
    assert count == len(set(articles)) and count > 1
    assert articles == js("Array.from(document.querySelectorAll('nav a'), a => a.hash.slice(1))")
    goals = {
        "a32": "Download a torrent here",
        "a33": "Send a torrent to another computer",
        "f94": "Continue a project on another computer",
        "f96": "Back up a project and test recovery",
    }
    first = [key for key in goals if key in articles]
    setup = [key for key in (
        "a36", "a06", "a23", "a40", "a44", "a45", "d52", "d53", "a31",
        "d43", "d44", "d41", "d42", "d45", "d47", "a37", "a38", "a30",
    ) if key in articles]
    assert js("document.querySelector('nav summary').textContent") == "Start here"
    assert first == js("Array.from(document.querySelectorAll('nav details:first-child a'), a => a.hash.slice(1))")
    if setup:
        assert js("document.querySelector('nav details:nth-child(2) summary').textContent") == "Set up sharing"
        assert setup == js("Array.from(document.querySelectorAll('nav details:nth-child(2) a'), a => a.hash.slice(1))")
    expect("document.querySelectorAll('nav details[open]').length === 1")
    expect("document.querySelector('nav details').open")
    expect("document.querySelector('article:not([hidden])').id === 'a32'")
    expect("document.querySelector('nav a[aria-current]').hash === '#a32'")
    expect("document.documentElement.scrollWidth <= innerWidth")
    media = js("document.images.length")
    if media:
        assert media == count
        expect("document.querySelector('#a32 img').naturalWidth === 904")
        expect("document.querySelector('#a32 img').clientWidth >= 810")
    capture("start")

    def play(key):
        image = f"document.querySelector('#{key} img')"
        expect(f"{image}.naturalWidth > 0")
        js(f"(document.querySelector('#{key} .play').click(),true)")
        expect(f"{image}.src.endsWith('{key}.gif') && {image}.complete && {image}.naturalWidth > 0")
        js(f"({image}.click(),true)")
        expect(f"{image}.src.endsWith('{key}.png') && {image}.naturalWidth > 0")

    if media:
        play("a32")
    # Old links still work, and links promoted from other chapters reopen Start here.
    js("(location.hash='a01',true)")
    expect("!document.getElementById('a01').hidden && !document.querySelector('nav details').open")
    for key in setup + first:
        js(f"(location.hash='{key}',true)")
        expect(f"!document.getElementById('{key}').hidden")
        expect(f"document.querySelector('nav details[open] a[aria-current]').hash === '#{key}'")
        if key in {"a36", "a44", "a45", "d44", "d47", "d52", "d53"}:
            expect("document.documentElement.scrollWidth <= innerWidth")
            if media:
                play(key)
            if key == "a36":
                capture("wizard")
        if key in goals:
            assert js("document.querySelector('nav a[aria-current]').textContent") == goals[key]
            assert js(f"document.querySelector('#{key} h1').textContent") == goals[key]
    js("(document.dispatchEvent(new KeyboardEvent('keydown',{key:'/'})),true)")
    expect("document.activeElement.id === 'search'")
    # Both a task label and the original recording title find the promoted entry.
    alias = js("document.getElementById('a32').dataset.recording || ''")
    for query in filter(None, (goals["a32"], alias)):
        js(f"(document.activeElement.value={json.dumps(query)}, document.activeElement.dispatchEvent(new Event('input')))")
        expect("document.querySelector('nav a:not([hidden])').hash === '#a32'")
    js("(document.activeElement.value='d23', document.activeElement.dispatchEvent(new Event('input')))")
    expect("document.querySelector('nav a:not([hidden])').hash === '#d23'")
    js("(document.activeElement.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',bubbles:true})))")
    expect("location.hash === '#d23' && !document.getElementById('d23').hidden")
    if media:
        expect("document.querySelector('#d23 img').naturalWidth === 904")
    capture("remember")
    js("(document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape'})),true)")
    expect("!document.querySelector('nav a[hidden]')")
    window.resize(390, 820)
    expect("innerWidth <= 400 && !document.getElementById('browse').open")
    js("(location.hash='f75',true)")
    expect("!document.getElementById('f75').hidden && document.querySelector('#f75 pre')")
    if media:
        expect("document.querySelector('#f75 img').naturalWidth === 904")
    expect("document.documentElement.scrollWidth <= innerWidth")
    capture("narrow")
    js("(history.back(),true)")
    expect("location.hash === '#d23' && !document.getElementById('d23').hidden")
    # WebKit renders the built-in search field's clear button from a data URI.
    allowed = (page.parent.as_uri() + "/", "data:image/")
    assert all(url.startswith(allowed) for url in requests), requests
    print(f"Passed local search, navigation and widths for {count} entries, {media} previews")
    window.destroy()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("index", type=Path)
    parser.add_argument("--screenshots", type=Path, help="Existing output directory for manual review")
    args = parser.parse_args()
    test(args.index.resolve(strict=True), args.screenshots)
