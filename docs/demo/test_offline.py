"""Offline guide packaging, link integrity and local-only media checks."""
import json
import re
import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

from clips import BASE, TRACE
from links import anchors
from offline import MANUALS, archive, manuals, render


class OfflineTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.entries = json.loads(TRACE.read_text())

    def test_desktop_manuals(self):
        index = render(self.entries, media=False)
        self.assertNotIn("<img", index)
        self.assertNotIn('href="media/', index)
        articles = re.findall(r'<article id="([^"]+)"', index)
        self.assertCountEqual(articles, self.entries)
        self.assertCountEqual(re.findall(r'<a href="#([^"]+)"', index), articles)
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp)
            manuals(dest, self.entries)
            for name in MANUALS:
                path = dest / name
                for link in re.findall(r"\]\(([^()\s]+)\)", path.read_text()):
                    if link.startswith(("http://", "https://")):
                        continue
                    filename, _, anchor = link.partition("#")
                    if filename == "Walkthroughs.html":
                        if anchor:
                            self.assertIn(anchor, articles)
                    else:
                        target = dest / filename if filename else path
                        self.assertTrue(target.is_file(), f"{name} -> {link}")
                        if anchor:
                            self.assertIn(anchor, anchors(target), f"{name} -> {link}")

    def test_yolo_sharing_navigation(self):
        for media in (True, False):
            index = render(self.entries, media=media)
            sharing = index.split("<summary>Set up sharing</summary>", 1)[1].split("</details>", 1)[0]
            links = re.findall(r'<a href="#([^"]+)"', sharing)
            start = links.index("a40")
            self.assertEqual(links[start:start + 7], ["a40", "a44", "a46", "a47", "a45", "d52", "d53"])

    def test_safe_local_archive(self):
        entry = dict(self.entries["a01"], title="<script>hello</script>",
                     steps=[{"key": 'A & B', "text": '"Example"', "command": "if x < y"}])
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "guide.zip"
            archive(path, {"a01": entry})
            with ZipFile(path) as z:
                self.assertEqual(z.namelist(), [
                    "GoSync/index.html", "GoSync/media/a01.gif", "GoSync/media/a01.png"])
                html = z.read("GoSync/index.html").decode("utf-8")
                self.assertNotIn(entry["title"], html)
                self.assertIn("&lt;script&gt;hello&lt;/script&gt;", html)
                self.assertIn("if x &lt; y", html)
                for url in re.findall(r'(?:src|href)="([^"]+)"', html):
                    if not url.startswith("#"):
                        self.assertEqual(z.read("GoSync/" + url), (BASE / Path(url).name).read_bytes())
            original = path.read_bytes()
            archive(path, {"a01": entry})
            self.assertEqual(original, path.read_bytes())
            with self.assertRaisesRegex(ValueError, "recording changed"):
                archive(path, {"a01": dict(entry, sha256="wrong")})
            with self.assertRaisesRegex(ValueError, "unexpected recording name"):
                archive(path, {"a01": dict(entry, gif="../another.gif")})
