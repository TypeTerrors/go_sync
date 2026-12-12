#!/usr/bin/env python3
"""Check source actions against the walkthrough inventory, independent of the host OS."""
import argparse
import ast
import csv
import hashlib
import json
import re
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
UI = ROOT / "internal/desktop/ui"
VIEW_DIRS = ("internal/cascade", "internal/tui", "internal/desktop/ui", "internal/desktop/platform", "cmd/server", "cmd/tray")


def string(node):
    if isinstance(node, ast.Constant) and isinstance(node.value, str):
        return node.value
    return ""


def gtk():
    """Inspect titles, dispatch IDs and accelerator bindings without starting GTK."""
    tree = ast.parse((UI / "dashboard_linux.py").read_text())
    buttons, tabs, shortcuts = set(), set(), set()
    for node in ast.walk(tree):
        if isinstance(node, ast.Call):
            name = ast.unparse(node.func)
            if name == "self.button":
                buttons.add(string(node.args[0]) + " → " + string(node.args[1]))
            elif name == "Gtk.Button":
                for kw in node.keywords:
                    if kw.arg == "label" and string(kw.value):
                        buttons.add(string(kw.value))
            elif name.endswith(".set_label") and name.startswith("self.controls["):
                action = string(node.func.value.slice)
                for s in (node.args[0].body, node.args[0].orelse) if isinstance(node.args[0], ast.IfExp) else node.args:
                    if string(s):
                        buttons.add(string(s) + " → " + action)
        if (isinstance(node, ast.For) and isinstance(node.iter, ast.List)
                and ast.unparse(node.target) in ("(key, title)", "(key, title, icon, shortcut)")):
            for row in node.iter.elts:
                if string(row.elts[0]):
                    buttons.add(string(row.elts[1]) + " → " + string(row.elts[0]))
        if isinstance(node, ast.Assign) and ast.unparse(node.targets[0]) == "definitions":
            tabs.update(string(row.elts[1]) for row in node.value.elts)
        if isinstance(node, ast.Dict):
            for key, value in zip(node.keys, node.values):
                if isinstance(key, ast.Attribute) and key.attr.startswith("KEY_"):
                    shortcuts.add("Ctrl+" + key.attr[4:] + " → " + string(value))
        if isinstance(node, ast.Compare):
            for key in node.comparators:
                if isinstance(key, ast.Attribute) and key.attr.startswith("KEY_"):
                    shortcuts.add("Escape" if key.attr == "KEY_Escape" else "Ctrl+" + key.attr[4:])
    return {"gtk/buttons": buttons, "gtk/tabs": tabs, "gtk/keys": shortcuts}


def appkit():
    src = (UI / "windows_darwin.m").read_text()
    pairs = re.findall(r'GSButton\([^;]*?,@"([^"]+)",@"([^"]+)",self,', src)
    pairs += re.findall(r'checkboxWithTitle:@"([^"]+)"[^;]+;[^;]+;\s*\w+\.identifier = @"([^"]+)"', src)
    buttons = {title + " → " + action for title, action in pairs}
    attrs = dict(re.findall(r'(\w+) = GSButton\([^;]*?,@"[^"]+",@"([^"]+)",self,', src))
    for attr, choices in re.findall(r'(\w+)\.title = ([^;]+);', src):
        if attr in attrs:
            buttons.update(title + " → " + attrs[attr] for title in re.findall(r'@"([^"]+)"', choices.split("?")[-1]))
    tabs = re.search(r'segmentedControlWithLabels:@\[([^]]+)\]', src)[1]
    menus = {title + " ⌘" + key + " → " + action for title, key, action in
             re.findall(r'@\[@"([^"]+)",@"([^"]+)",@"([^"]+)"\]', src) if len(key) == 1}
    menus.update(title + " ⌘" + key for title, key in
                 re.findall(r'addItemWithTitle:@"([^"]+)"[^;]+?keyEquivalent:@"([^"]+)"', src))
    return {"appkit/buttons": buttons, "appkit/tabs": set(re.findall(r'@"([^"]+)"', tabs)),
            "appkit/menus": menus}


def controls():
    out = json.loads(subprocess.check_output(["go", "run", "docs/demo/controls.go"], cwd=ROOT))
    catalog = (ROOT / "internal/catalog/catalog.go").read_text()
    nav = (ROOT / "internal/cascade/navigation.go").read_text()
    out["catalog/categories"] = re.findall(r'"([^"]+)"', re.search(r'var Categories = [^{]+{([^}]+)}', catalog)[1])
    out["catalog/sources"] = re.findall(r'{Name: "([^"]+)", Categories:', catalog)
    out["cascade/tabs"] = re.findall(r'"([^"]+)"', re.search(r'titles := [^{]+{([^}]+)}', nav)[1])
    out["cascade/tabs"].extend(re.findall(r'titles\[\d+\] = "([^"]+)"', nav))
    out.update(gtk())
    out.update(appkit())
    return {k: sorted(v) for k, v in sorted(out.items())}


def fingerprint():
    # Also catch layout or generated label changes that don't add or remove a dispatch rule.
    files = [f for directory in VIEW_DIRS for f in (ROOT / directory).iterdir()
             if f.suffix in (".go", ".py", ".m", ".h") and not f.name.endswith("_test.go")]
    files.append(ROOT / "internal/catalog/catalog.go")
    return {str(f.relative_to(ROOT)): hashlib.sha256(f.read_bytes()).hexdigest() for f in sorted(files)}


def load_topics():
    with (HERE / "topics.csv").open(newline="") as f:
        rows = list(csv.DictReader(f))
    topics = {r["id"]: set(r["target"].lower().split(" + ")) for r in rows}
    assert all(r["action"] and re.fullmatch("[A-F][0-9]{2}", r["id"]) for r in rows)
    assert len(rows) == len(topics), "duplicate topic"
    assert all(target in ({"shared"}, {"ubuntu"}, {"macos"}, {"ubuntu", "macos"}) for target in topics.values())
    return topics


def differences(current, mapping, topics):
    errors = []
    for group in sorted(set(current) | set(mapping)):
        found = set(current.get(group, []))
        links = mapping.get(group, {})
        for key in sorted(found - links.keys()):
            errors.append(f"{group} {key!r} has no guide")
        for key in sorted(links.keys() - found):
            errors.append(f"{group} {key!r} no longer appears in source")
        for key, value in links.items():
            ids = value.split()
            if not ids or set(ids) - topics.keys():
                errors.append(f"{group} {key!r} refers to unknown or empty topics {value!r}")
            platform = {"appkit": "macos", "gtk": "ubuntu"}.get(group.split("/")[0])
            if platform and not any(platform in topics.get(i, set()) for i in ids):
                errors.append(f"{group} {key!r} needs a {platform} topic")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--list", action="store_true", help="Show source inventory for review")
    parser.add_argument("--accept-views", action="store_true", help="Record reviewed source fingerprints")
    parser.add_argument("--strict-native", action="store_true", help="Require every Mac and Ubuntu clip")
    args = parser.parse_args()
    current = controls()
    if args.list:
        print(json.dumps(current, indent=2, ensure_ascii=False))
        return
    topics = load_topics()
    mapping = json.loads((HERE / "controls.json").read_text())
    errors = differences(current, mapping, topics)
    pending = {(k, p) for k, platforms in topics.items() for p in platforms}
    examples = {}
    for key, entry in json.loads((HERE / "walkthroughs.json").read_text()).items():
        item = entry["id"], entry["platform"].lower()
        for step in entry["steps"]:
            for flag in re.findall(r"--([a-z0-9-]+)", step.get("command", "")):
                examples.setdefault(flag, set()).add(entry["id"])
        if item not in pending:
            errors.append(f"duplicate or unexpected variant {key} {item}")
        pending.discard(item)
    for flag, value in mapping["cli/flags"].items():
        if not examples.get(flag, set()).intersection(value.split()):
            errors.append(f"missing command example for --{flag} in {value}")
    for topic, platform in sorted(pending):
        if platform != "macos" or args.strict_native:
            errors.append(f"missing {topic} {platform}")
    review = HERE / "review.json"
    actual = fingerprint()
    if not args.accept_views:
        before = json.loads(review.read_text())
        for f in sorted(set(before) | set(actual)):
            if before.get(f) != actual.get(f):
                errors.append(f"review affected clips for {f}")
    if errors:
        raise SystemExit("\n".join(errors))
    if args.accept_views:
        review.write_text(json.dumps(actual, indent=2) + "\n")
    count = sum(map(len, current.values()))
    print(f"Matched {count} inputs, menu labels and actions to {len(topics)} topics across {len(actual)} reviewed files")
    if pending:
        print(f"Open native checks ({len(pending)} macOS): " + " ".join(t for t, _ in sorted(pending)))


if __name__ == "__main__":
    main()
