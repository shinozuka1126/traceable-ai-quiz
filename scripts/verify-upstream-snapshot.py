#!/usr/bin/env python3
"""复核固定上游快照：归档 SHA-256、清单、文件数、路径与逐文件 blob。

只使用 Python 3 标准库。输入为 docs/upstream.md 记录的本地快照：

  python scripts/verify-upstream-snapshot.py \
      --archive .local/upstream/a798813/source.zip \
      --manifest .local/upstream/a798813/manifest.json \
      --git-repo ../互联网开发课程项目 \
      --expect-commit a798813fe06b0657b86e0ab84285adec2fdf2875 \
      --expect-tree 627d2613f5de6bc038ca98837a0704226ff699c0 \
      --expect-files 256

退出码 0 表示全部一致；1 表示归档、清单、路径或逐文件校验存在差异。
脚本不写入项目文件，不访问网络；只有传入 `--git-repo` 时才对该仓库执行
只读 Git 对象查询，用于把 ZIP/manifest 绑定到指定 commit/tree。

路径规则是严格的：ZIP 条目名必须与清单 path 逐字节一致；不接受按
哈希“唯一匹配”的别名，也不接受重复条目、绝对路径、反斜杠或 `..`。
这样错误路径不会因为内容碰巧相同而被放行。

清单文件的 SHA-256 与清单内记录的 archive_sha256 分开输出。后者只
证明归档字节与清单声明一致，不能单独证明归档来自某个 Git 提交。
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import subprocess
import sys
import zipfile
from pathlib import Path

SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
OID_RE = re.compile(r"^[0-9a-f]{40}$")
MODE_RE = re.compile(r"^(100644|100755|120000)$")


def git_blob_oid(data: bytes) -> str:
    header = b"blob %d\0" % len(data)
    return hashlib.sha1(header + data).hexdigest()


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for block in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def path_problem(name: str) -> str | None:
    """Return a reason when a path is not a plain canonical POSIX file path."""
    if not name:
        return "空路径"
    if name.startswith("/") or name.startswith("\\"):
        return "绝对路径"
    if "\\" in name:
        return "反斜杠路径"
    if "\x00" in name:
        return "包含 NUL"
    if name.endswith("/"):
        return "目录路径"
    parts = name.split("/")
    if any(part in ("", ".", "..") for part in parts):
        return "包含空段、. 或 .."
    return None


def non_empty_string(entry: dict, key: str) -> str | None:
    value = entry.get(key)
    return value if isinstance(value, str) and value else None


def validate_manifest(manifest: object, errors: list[str]) -> list[dict] | None:
    if not isinstance(manifest, dict):
        errors.append("清单根节点必须是 JSON 对象")
        return None

    for key in ("commit", "tree", "archive_sha256"):
        value = manifest.get(key)
        pattern = SHA256_RE if key == "archive_sha256" else OID_RE
        if not isinstance(value, str) or not pattern.fullmatch(value):
            errors.append(f"清单字段 {key} 缺失或格式非法")

    file_count = manifest.get("file_count")
    if not isinstance(file_count, int) or isinstance(file_count, bool):
        errors.append("清单字段 file_count 必须是整数")
        file_count = None

    files = manifest.get("files")
    if not isinstance(files, list):
        errors.append("清单字段 files 必须是数组")
        return None

    if file_count is not None and file_count != len(files):
        errors.append(f"file_count={file_count} 与 files 长度 {len(files)} 不一致")

    seen_paths: set[str] = set()
    folded_paths: dict[str, str] = {}
    valid_entries: list[dict] = []
    for index, entry in enumerate(files):
        label = f"files[{index}]"
        if not isinstance(entry, dict):
            errors.append(f"{label} 必须是对象")
            continue

        missing = [
            key
            for key in ("path", "mode", "type", "oid", "size", "sha256")
            if key not in entry
        ]
        if missing:
            errors.append(f"{label} 缺少字段: {', '.join(missing)}")
            continue

        path = non_empty_string(entry, "path")
        if path is None:
            errors.append(f"{label}.path 必须是非空字符串")
            continue
        problem = path_problem(path)
        if problem:
            errors.append(f"{label}.path {path!r} 非法: {problem}")
        if path in seen_paths:
            errors.append(f"清单存在重复路径: {path!r}")
        seen_paths.add(path)
        folded = path.casefold()
        previous = folded_paths.get(folded)
        if previous is not None and previous != path:
            errors.append(f"清单存在仅大小写不同的路径别名: {previous!r} / {path!r}")
        folded_paths[folded] = path

        mode = non_empty_string(entry, "mode")
        if mode is None or not MODE_RE.fullmatch(mode):
            errors.append(f"{path}: mode 必须是 100644/100755/120000")
        if entry.get("type") != "blob":
            errors.append(f"{path}: type 必须是 blob")

        oid = non_empty_string(entry, "oid")
        if oid is None or not OID_RE.fullmatch(oid):
            errors.append(f"{path}: oid 必须是 40 位小写十六进制")
        sha256 = non_empty_string(entry, "sha256")
        if sha256 is None or not SHA256_RE.fullmatch(sha256):
            errors.append(f"{path}: sha256 必须是 64 位小写十六进制")

        size = entry.get("size")
        if not isinstance(size, int) or isinstance(size, bool) or size < 0:
            errors.append(f"{path}: size 必须是非负整数")

        valid_entries.append(entry)

    return valid_entries


def run_git(repo: Path, *args: str) -> subprocess.CompletedProcess[bytes]:
    return subprocess.run(
        ["git", "-C", str(repo), *args],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )


def verify_git_source(
    repo: Path,
    commit: str,
    tree: str,
    expected: list[dict],
    errors: list[str],
) -> None:
    """Read-only bind the manifest to a real commit/tree in a local Git repo.

    `git cat-file -p` proves the commit object and its tree; `git ls-tree -r -z`
    proves the mode/blob OID set. Together with the archive-vs-manifest byte
    comparison in main(), this binds the ZIP bytes to the specified commit
    without trusting the manifest's self-reported commit/tree fields.
    """
    if not repo.is_dir():
        errors.append(f"--git-repo 不是目录: {repo}")
        return

    try:
        resolved = run_git(repo, "rev-parse", "--verify", f"{commit}^{{commit}}")
        if resolved.returncode != 0:
            errors.append(
                f"无法读取提交 {commit}: {resolved.stderr.decode('utf-8', 'replace').strip()}"
            )
            return
        resolved_commit = resolved.stdout.decode("ascii", "replace").strip()
        print(f"git.commit.resolved       {resolved_commit}")
        if resolved_commit != commit:
            errors.append(f"git rev-parse 返回 {resolved_commit}，期望 {commit}")

        cat_file = run_git(repo, "cat-file", "-p", commit)
        if cat_file.returncode != 0:
            errors.append(
                f"git cat-file -p {commit} 失败: "
                f"{cat_file.stderr.decode('utf-8', 'replace').strip()}"
            )
            return
        commit_tree = None
        for line in cat_file.stdout.decode("utf-8", "replace").splitlines():
            if line.startswith("tree "):
                commit_tree = line.split(" ", 1)[1].strip()
                break
        print(f"git.commit.tree           {commit_tree}")
        if not commit_tree:
            errors.append("git cat-file -p 输出缺少 tree 行")
        elif commit_tree != tree:
            errors.append(f"commit 的 tree {commit_tree} 与期望 {tree} 不一致")

        tree_query = run_git(repo, "rev-parse", "--verify", f"{commit}^{{tree}}")
        if tree_query.returncode != 0:
            errors.append(
                f"无法解析 {commit}^{{tree}}: "
                f"{tree_query.stderr.decode('utf-8', 'replace').strip()}"
            )
        else:
            queried_tree = tree_query.stdout.decode("ascii", "replace").strip()
            print(f"git.tree.resolved         {queried_tree}")
            if queried_tree != tree:
                errors.append(f"{commit}^{{tree}} 返回 {queried_tree}，期望 {tree}")

        listing = run_git(repo, "ls-tree", "-r", "-z", "--full-tree", commit)
        if listing.returncode != 0:
            errors.append(
                f"git ls-tree 失败: {listing.stderr.decode('utf-8', 'replace').strip()}"
            )
            return

        git_entries: dict[str, dict] = {}
        for record in listing.stdout.split(b"\0"):
            if not record:
                continue
            meta, separator, path_bytes = record.partition(b"\t")
            if not separator:
                errors.append(f"git ls-tree 记录缺少制表符: {record[:120]!r}")
                continue
            parts = meta.split(b" ")
            if len(parts) != 3:
                errors.append(f"git ls-tree 元数据非法: {meta[:120]!r}")
                continue
            try:
                mode, kind, oid = (part.decode("ascii") for part in parts)
                path = path_bytes.decode("utf-8")
            except UnicodeDecodeError as error:
                errors.append(f"git ls-tree 路径/元数据无法按 UTF-8 解码: {error}")
                continue
            if path in git_entries:
                errors.append(f"git tree 存在重复路径: {path!r}")
                continue
            git_entries[path] = {"mode": mode, "type": kind, "oid": oid}

        print(f"git.files                 {len(git_entries)}")
        manifest_paths = {entry["path"] for entry in expected}
        git_paths = set(git_entries)
        if manifest_paths != git_paths:
            for path in sorted(manifest_paths - git_paths)[:10]:
                errors.append(f"清单路径不在 commit tree 中: {path!r}")
            for path in sorted(git_paths - manifest_paths)[:10]:
                errors.append(f"commit tree 路径不在清单中: {path!r}")

        matched = 0
        for entry in expected:
            path = entry["path"]
            tree_entry = git_entries.get(path)
            if tree_entry is None:
                continue
            entry_ok = True
            if tree_entry["type"] != "blob":
                errors.append(f"{path}: git 类型是 {tree_entry['type']}，清单要求 blob")
                entry_ok = False
            if tree_entry["mode"] != entry["mode"]:
                errors.append(
                    f"{path}: git mode {tree_entry['mode']} != 清单 {entry['mode']}"
                )
                entry_ok = False
            if tree_entry["oid"] != entry["oid"]:
                errors.append(
                    f"{path}: git blob {tree_entry['oid']} != 清单 {entry['oid']}"
                )
                entry_ok = False
            if entry_ok:
                matched += 1
        print(f"git.verified              {matched}/{len(expected)}")
    except FileNotFoundError:
        errors.append("找不到 git 可执行文件，无法完成来源绑定")
    except OSError as error:
        errors.append(f"执行 git 失败: {error}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", default=".local/upstream/a798813/source.zip")
    parser.add_argument("--manifest", default=".local/upstream/a798813/manifest.json")
    parser.add_argument("--expect-commit", default=None)
    parser.add_argument("--expect-tree", default=None)
    parser.add_argument("--expect-files", type=int, default=256)
    parser.add_argument(
        "--git-repo",
        default=None,
        help="本机课程 Git 仓库路径；传入后读取 commit/tree 并与清单/归档绑定",
    )
    args = parser.parse_args()

    archive = Path(args.archive)
    manifest_path = Path(args.manifest)
    if not archive.is_file():
        print(f"FAIL 归档不存在: {archive}")
        return 1
    if not manifest_path.is_file():
        print(f"FAIL 清单不存在: {manifest_path}")
        return 1

    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as error:
        print(f"FAIL 无法读取清单: {error}")
        return 1

    errors: list[str] = []
    expected = validate_manifest(manifest, errors)
    if expected is None:
        print("RESULT           FAIL（清单结构非法）")
        for message in errors:
            print(f"  - {message}")
        return 1

    archive_sha = sha256_file(archive)
    manifest_sha = sha256_file(manifest_path)
    print(f"archive.sha256            {archive_sha}")
    print(f"manifest.sha256           {manifest_sha}")
    print(f"manifest.archive_sha256   {manifest.get('archive_sha256')}")
    if archive_sha != manifest.get("archive_sha256"):
        errors.append("归档 SHA-256 与清单 archive_sha256 不一致")

    print(f"commit                    {manifest.get('commit')}")
    print(f"tree                      {manifest.get('tree')}")
    if args.expect_commit and manifest.get("commit") != args.expect_commit:
        errors.append(
            f"清单 commit {manifest.get('commit')} 与期望 {args.expect_commit} 不一致"
        )
    if args.expect_tree and manifest.get("tree") != args.expect_tree:
        errors.append(
            f"清单 tree {manifest.get('tree')} 与期望 {args.expect_tree} 不一致"
        )

    by_path: dict[str, dict] = {}
    for entry in expected:
        path = entry["path"]
        if path not in by_path:
            by_path[path] = entry
    print(f"manifest.file_count       {manifest.get('file_count')}")
    print(f"manifest.files            {len(by_path)}")
    print(f"expect.files              {args.expect_files}")
    if len(by_path) != args.expect_files:
        errors.append(
            f"清单唯一路径数 {len(by_path)} 与期望 {args.expect_files} 不一致"
        )

    if args.git_repo:
        verify_git_source(
            Path(args.git_repo),
            manifest.get("commit", ""),
            manifest.get("tree", ""),
            expected,
            errors,
        )

    try:
        bundle = zipfile.ZipFile(archive)
    except (OSError, zipfile.BadZipFile) as error:
        print(f"FAIL 无法读取归档: {error}")
        return 1

    with bundle:
        infos = [info for info in bundle.infolist() if not info.is_dir()]
        print(f"archive.files             {len(infos)}")
        if len(infos) != len(by_path):
            errors.append(f"归档文件数 {len(infos)} 与清单唯一路径数 {len(by_path)} 不一致")

        seen: set[str] = set()
        folded_seen: dict[str, str] = {}
        for info in infos:
            name = info.filename
            problem = path_problem(name)
            if problem:
                errors.append(f"归档条目 {name!r} 非法: {problem}")
                continue
            if name in seen:
                errors.append(f"归档存在重复路径: {name!r}")
                continue
            seen.add(name)
            folded = name.casefold()
            previous = folded_seen.get(folded)
            if previous is not None and previous != name:
                errors.append(f"归档存在仅大小写不同的路径别名: {previous!r} / {name!r}")
            folded_seen[folded] = name

            entry = by_path.get(name)
            if entry is None:
                errors.append(f"归档条目不在清单中: {name!r}")
                continue

            try:
                data = bundle.read(info)
            except (OSError, RuntimeError, zipfile.BadZipFile) as error:
                errors.append(f"{name}: 无法读取归档条目: {error}")
                continue
            digest = hashlib.sha256(data).hexdigest()
            oid = git_blob_oid(data)
            if entry["size"] != len(data):
                errors.append(f"{name}: size {len(data)} != {entry['size']}")
            if entry["sha256"] != digest:
                errors.append(f"{name}: sha256 {digest} != {entry['sha256']}")
            if entry["oid"] != oid:
                errors.append(f"{name}: blob oid {oid} != {entry['oid']}")

    missing = sorted(set(by_path) - seen)
    if missing:
        errors.append(f"清单中 {len(missing)} 个路径未在归档中出现")
        for path in missing[:10]:
            print(f"MISSING {path!r}")

    verified = len(set(by_path) & seen)
    print(f"verified                  {verified}/{len(by_path)}")
    if errors:
        print(f"RESULT           FAIL ({len(errors)} 个差异)")
        for message in errors:
            print(f"  - {message}")
        return 1

    print(
        "RESULT           PASS"
        "（归档、清单、数量、路径、逐文件大小、SHA-256、blob OID 均一致）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
