#!/usr/bin/env python3
"""Real Git/linker fixtures; never creates or moves tags in the working project."""
import os
import plistlib
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path

from build_version import PACKAGE, ROOT, git, ldflags, metadata, verify_binary
from package_macos import normalize_archive
from package_notices import go_license


class DesktopArchiveTests(unittest.TestCase):
    def test_macos_declares_bonjour_services_for_all_peer_modes(self):
        info = plistlib.loads((ROOT / "deploy/macos/Info.plist").read_bytes())
        self.assertTrue(info["NSLocalNetworkUsageDescription"].strip())
        for service in ("_gosync-v2._tcp", "_gosync-session._tcp", "_gosync-lan._tcp"):
            self.assertIn(service, info["NSBonjourServices"])

    def test_ditto_times_and_order_vary_but_modes_and_forks_survive(self):
        files = [
            ("GoSync.app/", 0o40755, b""),
            ("GoSync.app/Contents/MacOS/gosync", 0o100755, b"executable"),
            ("GoSync.app/Contents/_CodeSignature/CodeResources", 0o100644, b"signature"),
            ("__MACOSX/GoSync.app/Contents/MacOS/._gosync", 0o100644, b"fork"),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            source, result = Path(tmp) / "native.zip", Path(tmp) / "app.zip"
            archives = []
            for day, sequence in enumerate((files, reversed(files)), 1):
                with zipfile.ZipFile(source, "w") as native:
                    for name, mode, data in sequence:
                        info = zipfile.ZipInfo(name, (2026, 12, day, 15, 0, 0))
                        info.extra = b"UX\x08\x00" + bytes([day]) * 8
                        info.external_attr = mode << 16
                        native.writestr(info, data)
                normalize_archive(source, result, "1735689600")
                archives.append(result.read_bytes())
            self.assertEqual(*archives)
            with zipfile.ZipFile(result) as output:
                for name, mode, data in files:
                    self.assertEqual(output.read(name), data)
                    self.assertEqual(output.getinfo(name).external_attr >> 16, mode)
                    self.assertEqual(output.getinfo(name).date_time, (2025, 1, 1, 0, 0, 0))


class PackageNoticeTests(unittest.TestCase):
    def test_homebrew_license_without_replacing_standard_or_unrelated_notices(self):
        with tempfile.TemporaryDirectory() as temp:
            keg = Path(temp)
            root = keg / "libexec"
            root.mkdir()
            relocated = keg / "LICENSE"
            relocated.write_bytes(b"Copyright 2009 The Go Authors.\n")
            with self.assertRaises(FileNotFoundError):
                go_license(root).read_bytes()
            (keg / "INSTALL_RECEIPT.json").write_text("{}")
            self.assertEqual(go_license(root), relocated)
            local = root / "LICENSE"
            local.write_text("standard layout")
            self.assertEqual(go_license(root), local)
            local.unlink()
            relocated.write_text("unrelated package")
            with self.assertRaises(FileNotFoundError):
                go_license(root).read_bytes()

    def test_notices_match_with_and_without_extracted_sources(self):
        with tempfile.TemporaryDirectory(prefix="gosync-notices-") as temp:
            root = Path(temp)
            proxy = root / "proxy"
            module = "example.org/fixture"
            files = proxy / module / "@v"
            files.mkdir(parents=True)
            (root / "go.mod").write_text(f"module example.org/test\n\ngo 1.23\nrequire {module} v1.0.0\n")
            (files / "v1.0.0.info").write_text('{"Version":"v1.0.0","Time":"2025-01-01T00:00:00Z"}')
            mod = f"module {module}\n\ngo 1.23\n"
            (files / "v1.0.0.mod").write_text(mod)
            with zipfile.ZipFile(files / "v1.0.0.zip", "w") as archive:
                prefix = module + "@v1.0.0/"
                archive.writestr(prefix + "go.mod", mod)
                for filename in ("LICENCE", "License.txt", "COPYRIGHT", "NOTICE.md", "COPYING", "README"):
                    archive.writestr(prefix + filename, filename)
            goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
            env = dict(os.environ, GOWORK="off", GOPROXY=proxy.as_uri(), GOSUMDB="off", GOPRIVATE="",
                       GOTOOLCHAIN="local", PATH=str(goroot / "bin") + os.pathsep + os.environ["PATH"],
                       GONOPROXY="none", GOFLAGS="-modcacherw", GOMODCACHE=str(root / "warm"))
            subprocess.run(["go", "mod", "download", module], cwd=root, env=env, check=True)
            checksums = (root / "go.sum").read_bytes()
            expected = {"Go-LICENSE", "Go-PATENTS"} | {
                "example.org_fixture-" + n for n in ("LICENCE", "License.txt", "COPYRIGHT", "NOTICE.md", "COPYING")
            }
            command = [sys.executable, ROOT / "scripts/package_notices.py"]
            for cache in ("warm", "empty"):
                env["GOMODCACHE"] = str(root / cache)
                output = root / (cache + "-notices")
                subprocess.run([*command, output], cwd=root, env=env, check=True)
                self.assertEqual(expected, {entry.name for entry in output.iterdir()})
                self.assertEqual(checksums, (root / "go.sum").read_bytes())
            # Missing source archives must fail the build instead of silently omitting a notice.
            env.update(GOMODCACHE=str(root / "missing"), GOPROXY="off")
            result = subprocess.run([*command, root / "bad"], cwd=root, env=env, capture_output=True, check=False)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn(b"example.org/fixture", result.stderr)


class BuildVersionTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="gosync-version-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        subprocess.run(["git", "init", "-q", str(self.root)], check=True)
        git(self.root, "config", "user.name", "GoSync build test")
        git(self.root, "config", "user.email", "build@example.invalid")
        (self.root / ".gitignore").write_text("/dist/\n")
        (self.root / "go.mod").write_text("module github.com/TypeTerrors/go_sync\n\ngo 1.25.0\n")
        package = self.root / "internal/version"
        package.mkdir(parents=True)
        shutil.copyfile(ROOT / "internal/version/version.go", package / "version.go")
        for binary in ("server", "tray"):
            command = self.root / "cmd" / binary
            command.mkdir(parents=True)
            product = "GoSync Desktop" if binary == "tray" else "GoSync"
            (command / "main.go").write_text('package main\nimport("fmt";"' + PACKAGE + '")\nfunc main(){fmt.Println("' + product + ' "+version.Summary())}\n')
        self.commit()
        self.sha = git(self.root, "rev-parse", "HEAD")
        self.tag = "v_" + self.sha[:6] + ".6b02a58f"
        git(self.root, "tag", self.tag)
        self.env = {"GOSYNC_RELEASE_TAG": self.tag, "GOSYNC_RELEASE_COMMIT": self.sha}

    def commit(self):
        git(self.root, "add", ".")
        git(self.root, "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")

    def test_developer_build_never_infers_an_existing_release(self):
        info = metadata(self.root, {})
        self.assertEqual(info["tag"], "dev")
        self.assertEqual(ldflags(info), "")
        self.assertFalse(info["release"])
        (self.root / "untracked.go").write_text("package ignored\n")
        self.assertTrue(metadata(self.root, {})["dirty"])

    def test_release_rejects_mismatch_missing_tag_and_unsafe_values(self):
        cases = [
            {"GOSYNC_RELEASE_TAG": self.tag},
            {"GOSYNC_RELEASE_COMMIT": self.sha},
            {**self.env, "GOSYNC_RELEASE_TAG": "v_ffffff.6b02a58f"},
            {**self.env, "GOSYNC_RELEASE_COMMIT": "a" * 40},
            {**self.env, "GOSYNC_RELEASE_TAG": self.tag + " $(touch forbidden)"},
            {**self.env, "GOSYNC_RELEASE_TAG": self.tag + "\n"},
            {**self.env, "GOSYNC_RELEASE_TAG": self.tag + "0"},
        ]
        for env in cases:
            with self.subTest(env=env), self.assertRaises(ValueError):
                metadata(self.root, env)
        (self.root / "new").write_text("second source\n")
        self.commit()
        with self.assertRaisesRegex(ValueError, "checked-out commit"):
            metadata(self.root, self.env)
        git(self.root, "tag", "-f", self.tag)
        git(self.root, "checkout", "-q", "--detach", self.sha)
        with self.assertRaisesRegex(ValueError, "different commit"):
            metadata(self.root, self.env)

    def test_release_refuses_source_edits_but_allows_ignored_build_products(self):
        (self.root / "dist").mkdir()
        (self.root / "dist/generated").write_text("output\n")
        self.assertFalse(metadata(self.root, self.env)["dirty"])
        source = self.root / "internal/version/version.go"
        source.write_text(source.read_text() + "// changed source\n")
        with self.assertRaisesRegex(ValueError, "clean"):
            metadata(self.root, self.env)
        git(self.root, "checkout", "--", str(source))
        (self.root / "untracked.go").write_text("package main\n")
        with self.assertRaisesRegex(ValueError, "clean"):
            metadata(self.root, self.env)

    def test_real_linker_stamps_both_binaries_and_rejects_stale_packages(self):
        info = metadata(self.root, self.env)
        build_env = dict(os.environ, CGO_ENABLED="0")
        # Do not let a cross-build or developer GOFLAGS alter this native fixture.
        for key in ("GOOS", "GOARCH", "GOFLAGS", "GOWORK"):
            build_env.pop(key, None)
        system = subprocess.check_output(["go", "env", "GOHOSTOS"], text=True).strip()
        arch = subprocess.check_output(["go", "env", "GOHOSTARCH"], text=True).strip()
        for command in ("server", "tray"):
            binary = self.root / "dist" / command
            subprocess.run(["go", "build", "-trimpath", "-buildvcs=true", "-ldflags", ldflags(info),
                            "-o", str(binary), "./cmd/" + command], cwd=self.root, env=build_env, check=True)
            product = "GoSync Desktop" if command == "tray" else "GoSync"
            self.assertEqual(subprocess.check_output([str(binary)], text=True).strip(), product + " " + self.tag + " (commit " + self.sha + ")")
            verify_binary(binary, info, system, arch, product)
            with self.assertRaisesRegex(ValueError, "version mismatch"):
                verify_binary(binary, metadata(self.root, {}), system, arch, product)
            with self.assertRaisesRegex(ValueError, "GOARCH"):
                verify_binary(binary, info, system, "unknown")

    def test_shell_build_rejects_invalid_identity_before_compiling(self):
        scripts = self.root / "scripts"
        scripts.mkdir()
        for filename in ("build-release.sh", "build-tray.sh", "build_version.py"):
            shutil.copyfile(ROOT / "scripts" / filename, scripts / filename)
        self.commit()
        env = dict(os.environ, GOSYNC_RELEASE_TAG="v_bad.$(echo unexpected)", GOSYNC_RELEASE_COMMIT=self.sha)
        for script in ("build-release.sh", "build-tray.sh"):
            result = subprocess.run(["sh", str(scripts / script)], env=env, capture_output=True, text=True, check=False)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("GoSync build identity", result.stderr)
            self.assertFalse((self.root / "dist").exists())

    def test_developer_packaging_accepts_linked_git_worktree_metadata(self):
        with tempfile.TemporaryDirectory(prefix="gosync-version-worktree-") as directory:
            worktree = Path(directory) / "checkout"
            git(self.root, "worktree", "add", "-q", "--detach", str(worktree), self.sha)
            try:
                info = metadata(worktree, {})
                binary = worktree / "dist/server"
                env = dict(os.environ, CGO_ENABLED="0")
                for key in ("GOOS", "GOARCH", "GOFLAGS", "GOWORK"):
                    env.pop(key, None)
                subprocess.run(["go", "build", "-trimpath", "-buildvcs=true", "-o", str(binary), "./cmd/server"],
                               cwd=worktree, env=env, check=True)
                system, arch = subprocess.check_output(["go", "env", "GOHOSTOS", "GOHOSTARCH"], text=True).splitlines()
                verify_binary(binary, info, system, arch)
                self.assertTrue(subprocess.check_output([str(binary), "--version"], text=True).startswith("GoSync dev"))
            finally:
                git(self.root, "worktree", "remove", "--force", str(worktree))


if __name__ == "__main__":
    unittest.main()
