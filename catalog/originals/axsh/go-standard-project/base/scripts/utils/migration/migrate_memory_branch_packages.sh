#!/usr/bin/env bash
# Migrate legacy flat memory branch packages to hierarchical branch directories.
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: scripts/utils/migration/migrate_memory_branch_packages.sh [options]

Move prompts/memory/branches/BR-<slug>-<merge-base>/ packages whose original
branch contains slashes to prompts/memory/branches/<branch>/BR-<merge-base>/.
Original branch names are read from recorded intake events.
Packages with unknown or ambiguous origins, or with an existing destination,
are left unchanged. Recorded events are not modified.

Options:
  --apply                 Apply the migration (default: dry-run)
  --map <oldID>=<branch>  Specify the original branch of a legacy package.
                          Can be repeated.
  --root <dir>            Repository root (default: current directory)
  -h, --help              Show this help

Examples:
  scripts/utils/migration/migrate_memory_branch_packages.sh
  scripts/utils/migration/migrate_memory_branch_packages.sh --apply
  scripts/utils/migration/migrate_memory_branch_packages.sh --map 'BR-feature-a-12345678=feature/a' --apply
EOF
}

for arg in "$@"; do
  case "$arg" in
    -h|--help) usage; exit 0 ;;
  esac
done

PY=""
for candidate in python3 python py; do
  if command -v "$candidate" >/dev/null 2>&1 && "$candidate" -c 'import sys; sys.exit(0 if sys.version_info[0] == 3 else 1)' >/dev/null 2>&1; then
    PY="$candidate"
    break
  fi
done
if [ -z "$PY" ]; then
  echo "[ERROR] Python 3 is required." >&2
  exit 1
fi

"$PY" - "$@" <<'PY'
import argparse
import hashlib
import json
import os
import re
import sqlite3
import stat
import sys
from pathlib import Path

parser = argparse.ArgumentParser(prog="migrate_memory_branch_packages.sh", add_help=False)
parser.add_argument("--apply", action="store_true")
parser.add_argument("--map", action="append", default=[])
parser.add_argument("--root", default=".")
args = parser.parse_args()

root = Path(args.root).resolve()
memory = root / "prompts" / "memory"
branches = memory / "branches"

def warn(msg):
    print("[WARN] " + msg, file=sys.stderr)

def is_link(p):
    try:
        st = os.lstat(p)
    except FileNotFoundError:
        return False
    if stat.S_ISLNK(st.st_mode):
        return True
    # Windows junctions and other reparse points.
    attrs = getattr(st, "st_file_attributes", 0)
    return bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))

def valid_branch(b):
    if not b or b == "@" or b.startswith("-") or ".." in b or "@{" in b:
        return False
    if any(ord(c) <= 32 or ord(c) == 127 or c in '~^:?*[\\<>"|' for c in b):
        return False
    for part in b.split("/"):
        if not part or part.startswith(".") or part.endswith(".") or part.endswith(".lock"):
            return False
        if re.fullmatch(r"CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9]", part.split(".")[0].upper()):
            return False
    return True

def slugify(name):
    s = re.sub(r"[^A-Za-z0-9._-]", "-", name)
    s = re.sub(r"-{2,}", "-", s).strip("-")
    if len(s) > 64:
        s = s[:56] + "-" + hashlib.sha256(name.encode("utf-8")).hexdigest()[:7]
    return s

mappings = {}

def add(old_id, branch):
    if isinstance(old_id, str) and old_id and isinstance(branch, str) and branch:
        mappings.setdefault(old_id, set()).add(branch)

def read_event(event, source):
    if not isinstance(event, dict):
        return
    bp = event.get("branch_package")
    if isinstance(bp, dict):
        branch = bp.get("branch")
        if not branch and isinstance(event.get("git"), dict):
            branch = event["git"].get("branch")
        add(bp.get("id"), branch)

def load_json(path):
    try:
        with open(path, "r", encoding="utf-8") as f:
            read_event(json.load(f), path)
    except (OSError, ValueError) as e:
        warn("cannot read event {}: {}".format(path, e))

overrides = {}
for item in args.map:
    old_id, sep, branch = item.partition("=")
    if not sep or not old_id or not branch:
        parser.error("--map requires <oldID>=<branch>")
    if old_id in overrides and overrides[old_id] != branch:
        parser.error("conflicting --map values for " + old_id)
    overrides[old_id] = branch

intake = memory / "var" / "intake"
if intake.is_dir():
    for current, dirs, files in os.walk(intake):
        dirs[:] = [d for d in dirs if d != "_tmp"]
        for name in files:
            if name.endswith(".json"):
                load_json(Path(current) / name)

    index = intake / "index.db"
    if index.is_file():
        try:
            conn = sqlite3.connect(index.as_uri() + "?mode=ro", uri=True)
            try:
                rows = conn.execute("SELECT branch, branch_package FROM intake_events").fetchall()
            finally:
                conn.close()
            for branch, key in rows:
                if not branch or not key:
                    continue
                if key.startswith("BR-"):
                    add(key, branch)
                    continue
                marker = ":" + branch + ":"
                pos = key.rfind(marker)
                if pos >= 0:
                    merge_base = key[pos + len(marker):]
                    add("BR-{}-{}".format(slugify(branch), merge_base[:8]), branch)
        except sqlite3.Error as e:
            warn("cannot read index {}: {}".format(index, e))

log = memory / "var" / "logs" / "agent-notify.ndjson"
if log.is_file():
    try:
        with open(log, "r", encoding="utf-8") as f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                try:
                    event = json.loads(line)
                except ValueError:
                    continue
                read_event(event, log)
    except OSError as e:
        warn("cannot read log {}: {}".format(log, e))

if not branches.is_dir():
    print("No memory branch packages found.")
    sys.exit(0)

for p in (root / "prompts", memory, branches):
    if is_link(p):
        print("[ERROR] refusing to use linked directory {}".format(p), file=sys.stderr)
        sys.exit(1)

mode = "MOVE" if args.apply else "DRY-RUN"
failed = False
moved = 0

for name in sorted(os.listdir(branches)):
    src = branches / name
    if not name.startswith("BR-") or not src.is_dir():
        continue
    if is_link(src):
        warn("{} is a symbolic link or junction; leaving it unchanged".format(name))
        continue
    if not (src / "skills").is_dir():
        continue

    if name in overrides:
        candidates = {overrides[name]}
    else:
        candidates = mappings.get(name, set())

    if not candidates:
        warn("{}: original branch is unknown; leaving it unchanged (use --map to specify it)".format(name))
        continue
    if len(candidates) > 1:
        warn("{}: ambiguous original branches {}; leaving it unchanged".format(name, ", ".join(sorted(candidates))))
        continue

    branch = next(iter(candidates))
    if not valid_branch(branch):
        warn("{}: invalid branch {!r}; leaving it unchanged".format(name, branch))
        continue
    if "/" not in branch:
        print("[KEEP] {} (branch {} has no slash)".format(name, branch))
        continue

    prefix = "BR-" + slugify(branch) + "-"
    if name.startswith(prefix):
        short = name[len(prefix):]
    else:
        short = name.rsplit("-", 1)[-1]
    if not re.fullmatch(r"[A-Za-z0-9]+", short or ""):
        warn("{}: cannot determine merge base; leaving it unchanged".format(name))
        continue

    parts = branch.split("/") + ["BR-" + short]
    dest = branches.joinpath(*parts)
    rel_src = src.relative_to(root).as_posix()
    rel_dest = dest.relative_to(root).as_posix()

    blocked = False
    current = branches
    for part in parts:
        current = current / part
        if is_link(current):
            warn("{}: destination path {} is a symbolic link or junction; leaving it unchanged".format(name, rel_dest))
            blocked = True
            break
        if os.path.lexists(current) and current != dest and not current.is_dir():
            warn("{}: destination parent {} is not a directory; leaving it unchanged".format(name, current))
            blocked = True
            break
    if blocked:
        continue
    if os.path.lexists(dest):
        warn("{}: destination {} already exists; leaving it unchanged".format(name, rel_dest))
        continue

    print("[{}] {} -> {}".format(mode, rel_src, rel_dest))
    if args.apply:
        try:
            dest.parent.mkdir(parents=True, exist_ok=True)
            os.rename(src, dest)
        except OSError as e:
            print("[ERROR] failed to move {}: {}".format(rel_src, e), file=sys.stderr)
            failed = True
            continue
    moved += 1

print("{} package(s) {}.".format(moved, "moved" if args.apply else "would be moved"))
sys.exit(1 if failed else 0)
PY
