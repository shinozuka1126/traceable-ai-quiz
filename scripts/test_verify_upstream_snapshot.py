#!/usr/bin/env python3
"""Regression tests for scripts/verify-upstream-snapshot.py.

Run from the repository root:

    python scripts/test_verify_upstream_snapshot.py

Only standard library is used. Fixtures are written to a temporary directory;
the fixed .local/upstream snapshot is never touched.
"""

from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
import warnings
import zipfile
from pathlib import Path

SCRIPT = Path(__file__).with_name("verify-upstream-snapshot.py")
COMMIT = "a" * 40
TREE = "b" * 40


def git_blob_oid(data: bytes) -> str:
    return hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest()


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def entry(path: str, data: bytes) -> dict:
    return {
        "path": path,
        "mode": "100644",
        "type": "blob",
        "oid": git_blob_oid(data),
        "size": len(data),
        "sha256": sha256(data),
    }


def write_case(
    root: Path,
    files: dict[str, bytes],
    *,
    zip_transform=None,
    manifest_transform=None,
) -> tuple[Path, Path]:
    archive = root / "fixture.zip"
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", UserWarning)
        with zipfile.ZipFile(archive, "w") as bundle:
            if zip_transform is None:
                for path, data in files.items():
                    bundle.writestr(path, data)
            else:
                zip_transform(bundle, files)

    manifest = {
        "commit": COMMIT,
        "tree": TREE,
        "archive_sha256": sha256(archive.read_bytes()),
        "file_count": len(files),
        "files": [entry(path, data) for path, data in files.items()],
    }
    if manifest_transform is not None:
        manifest_transform(manifest)
    manifest_path = root / "manifest.json"
    manifest_path.write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    return archive, manifest_path


def run(archive: Path, manifest: Path, expect_files: int = 2) -> subprocess.CompletedProcess:
    env = {**os.environ, "PYTHONIOENCODING": "utf-8"}
    return subprocess.run(
        [
            sys.executable,
            str(SCRIPT),
            "--archive",
            str(archive),
            "--manifest",
            str(manifest),
            "--expect-files",
            str(expect_files),
        ],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env=env,
        check=False,
    )


class SnapshotVerifierTests(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.root = Path(self.temp.name)
        self.files = {
            "a.txt": b"alpha\n",
            "dir/b.txt": b"bravo\n",
        }

    def tearDown(self) -> None:
        self.temp.cleanup()

    def assert_failure(self, result: subprocess.CompletedProcess, needle: str) -> None:
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn(needle, result.stdout)

    def test_baseline_passes(self) -> None:
        archive, manifest = write_case(self.root, self.files)
        result = run(archive, manifest)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("RESULT           PASS", result.stdout)

    def test_renamed_zip_entry_fails(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                bundle.writestr("renamed/" + path, data)

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "归档条目不在清单中")

    def test_duplicate_zip_entry_fails(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                bundle.writestr(path, data)
                bundle.writestr(path, data)

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "归档存在重复路径")

    def test_dot_alias_fails(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                bundle.writestr("./" + path, data)

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "包含空段、. 或 ..")

    def test_case_alias_fails(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                bundle.writestr(path, data)
                bundle.writestr(path.upper(), data)

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "仅大小写不同的路径别名")

    def test_tampered_bytes_fail(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                bundle.writestr(path, data + b"x")

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "sha256")

    def test_missing_archive_entry_fails(self) -> None:
        def transform(bundle, files):
            for path, data in files.items():
                if path == "a.txt":
                    continue
                bundle.writestr(path, data)

        archive, manifest = write_case(self.root, self.files, zip_transform=transform)
        self.assert_failure(run(archive, manifest), "MISSING")

    def test_manifest_extra_path_fails(self) -> None:
        def transform(manifest):
            manifest["files"].append(entry("extra.txt", b"extra\n"))
            manifest["file_count"] = len(manifest["files"])

        archive, manifest = write_case(self.root, self.files, manifest_transform=transform)
        self.assert_failure(run(archive, manifest), "清单唯一路径数 3 与期望 2")

    def test_manifest_duplicate_path_fails(self) -> None:
        def transform(manifest):
            manifest["files"].append(dict(manifest["files"][0]))
            manifest["file_count"] = len(manifest["files"])

        archive, manifest = write_case(self.root, self.files, manifest_transform=transform)
        self.assert_failure(run(archive, manifest), "清单存在重复路径")

    def test_manifest_case_alias_fails(self) -> None:
        def transform(manifest):
            alias = dict(manifest["files"][0])
            alias["path"] = alias["path"].upper()
            manifest["files"].append(alias)
            manifest["file_count"] = len(manifest["files"])

        archive, manifest = write_case(self.root, self.files, manifest_transform=transform)
        self.assert_failure(run(archive, manifest), "仅大小写不同的路径别名")

    def test_manifest_field_edit_fails(self) -> None:
        def transform(manifest):
            manifest["files"][0]["sha256"] = "0" * 64

        archive, manifest = write_case(self.root, self.files, manifest_transform=transform)
        self.assert_failure(run(archive, manifest), "sha256")


if __name__ == "__main__":
    unittest.main(verbosity=2)
