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
    count = js("document.querySelectorAll('article').length")
    assert count == js("document.querySelectorAll('nav a').length") and count > 1
    expect("document.querySelector('article:not([hidden])').id === 'a01'")
    expect("document.documentElement.scrollWidth <= innerWidth")
    media = js("document.images.length")
    if media:
        assert media == count
        expect("document.querySelector('#a01 img').naturalWidth === 904")
        expect("document.querySelector('#a01 img').clientWidth >= 810")
        capture("start")
        js("(document.querySelector('#a01 .play').click(),true)")
        expect("document.querySelector('#a01 img').src.endsWith('a01.gif') && document.querySelector('#a01 img').complete")
        js("(document.querySelector('#a01 img').click(),true)")
        expect("document.querySelector('#a01 img').src.endsWith('a01.png')")
    js("(document.dispatchEvent(new KeyboardEvent('keydown',{key:'/'})),true)")
    expect("document.activeElement.id === 'search'")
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
