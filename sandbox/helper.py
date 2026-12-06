"""Trusted file broker inside the container. No host paths or shell interpolation.

Deferred prototype: see docs/script-analysis-roadmap.md; not called by normal builds.
All opens walk directory descriptors with O_NOFOLLOW. The task cannot substitute
symlinks between validation and use. Hardlinks/devices are rejected as well.
"""
import base64
import datetime
import fnmatch
import json
import os
import re
import stat
import sys

MAX_BYTES = 64 * 1024 * 1024
MAX_FILES = 1000
MAX_TEXT = 4 * 1024 * 1024
ROOTS = {"workspace": "/workspace", "inputs": "/inputs"}


def components(name, write=False):
    name = name or "/workspace"
    if "\\" in name or ":" in name or "\x00" in name:
        raise ValueError("invalid path")
    if not name.startswith("/"):
        name = "/workspace/" + name
    parts = name.split("/")[1:]
    if parts[-1:] == [""]:
        parts.pop()
    if not parts or parts[0] not in ROOTS or any(p in ("", ".", "..") for p in parts[1:]):
        if name in (".", "/workspace/."):
            return "workspace", []
        raise ValueError("outside sandbox file roots")
    if write and parts[0] != "workspace":
        raise ValueError("input files are read only")
    return parts[0], parts[1:]


def open_dir(root, parts, create=False):
    fd = os.open(ROOTS[root], os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        for part in parts:
            if create:
                try:
                    os.mkdir(part, mode=0o700, dir_fd=fd)
                except FileExistsError:
                    pass
            next_fd = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        return fd
    except BaseException:
        os.close(fd)
        raise


def open_file(name, write=False, seed=False):
    root, parts = components(name, write=write and not seed)
    if not parts:
        raise ValueError("file required")
    parent = open_dir(root, parts[:-1], create=write)
    try:
        flags = os.O_NOFOLLOW | os.O_NONBLOCK | (os.O_WRONLY | os.O_CREAT if write else os.O_RDONLY)
        fd = os.open(parts[-1], flags, 0o600, dir_fd=parent)
    finally:
        os.close(parent)
    info = os.fstat(fd)
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
        os.close(fd)
        raise ValueError("only regular, unlinked files are allowed")
    if write:
        os.ftruncate(fd, 0)
    return os.fdopen(fd, "wb" if write else "rb")


def read_file(name, maximum=MAX_TEXT):
    with open_file(name) as f:
        result = f.read(maximum + 1)
    if len(result) > maximum:
        raise ValueError("file exceeds size limit")
    return result


def entries(name, recursive=False, budget=None):
    if budget is None:
        budget = [0]
    root, parts = components(name)
    fd = open_dir(root, parts)
    base = "/" + root + ("/" + "/".join(parts) if parts else "")
    try:
        for entry in sorted(os.listdir(fd)):
            budget[0] += 1
            if budget[0] > MAX_FILES * 2:
                raise ValueError("too many directory entries")
            info = os.stat(entry, dir_fd=fd, follow_symlinks=False)
            if stat.S_ISLNK(info.st_mode) or (not stat.S_ISDIR(info.st_mode) and (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1)):
                raise ValueError("links or special files are not exportable")
            full = base + "/" + entry
            yield {"Path": full, "IsDir": stat.S_ISDIR(info.st_mode), "Size": info.st_size,
                   "ModifiedAt": datetime.datetime.fromtimestamp(info.st_mtime, datetime.timezone.utc).isoformat()}
            if recursive and stat.S_ISDIR(info.st_mode):
                yield from entries(full, True, budget)
    finally:
        os.close(fd)


def dispatch(op, req):
    if op == "attest":
        from pathlib import Path
        status = dict(line.split(":", 1) for line in Path("/proc/self/status").read_text().splitlines() if ":" in line)
        if os.getuid() != 1000 or status["NoNewPrivs"].strip() != "1" or status["Seccomp"].strip() != "2":
            raise ValueError("uid/no-new-privileges/seccomp not enforced")
        if any(int(status[k].strip(), 16) for k in ("CapEff", "CapPrm", "CapBnd")):
            raise ValueError("capabilities not dropped")
        if set(os.listdir("/sys/class/net")) != {"lo"}:
            raise ValueError("unexpected network interface")
        cgroup = Path("/sys/fs/cgroup")
        if int((cgroup / "memory.max").read_text()) != 2 * 1024**3 or int((cgroup / "pids.max").read_text()) != 128:
            raise ValueError("resource limits not enforced")
        if int((cgroup / "memory.swap.max").read_text()) != 0:
            raise ValueError("swap limit not enforced")
        quota, period = map(int, (cgroup / "cpu.max").read_text().split())
        if quota != 2 * period:
            raise ValueError("CPU quota not enforced")
        mounts = {line.split()[1]: set(line.split()[3].split(",")) for line in Path("/proc/mounts").read_text().splitlines()}
        if "ro" not in mounts.get("/", set()) or "ro" not in mounts.get("/inputs", set()):
            raise ValueError("read-only mounts not enforced")
        return {"ok": True}
    if op == "seed":
        if not isinstance(req, list) or len(req) > MAX_FILES:
            raise ValueError("invalid input manifest")
        total = 0
        for item in req:
            name = item["path"]
            if name.startswith("/") or any(p in ("", ".", "..") for p in name.split("/")):
                raise ValueError("invalid input path")
            data = base64.b64decode(item["data"], validate=True)
            total += len(data)
            if total > MAX_BYTES:
                raise ValueError("input exceeds limit")
            with open_file("/inputs/" + name, write=True, seed=True) as f:
                f.write(data)
        return None
    if op == "export":
        result, total = [], 0
        for item in entries("/workspace", True):
            if item["IsDir"]:
                continue
            data = read_file(item["Path"], MAX_BYTES - total)
            total += len(data)
            result.append({"path": item["Path"][len("/workspace/"):], "data": base64.b64encode(data).decode("ascii")})
            if len(result) > MAX_FILES:
                raise ValueError("too many exported files")
        return result
    name = req.get("FilePath") or req.get("Path") or "/workspace"
    if op == "read":
        lines = read_file(name).decode("utf-8").splitlines()
        offset, limit = max(1, req.get("Offset", 1)) - 1, req.get("Limit", 0)
        return {"Content": "\n".join(lines[offset:offset + (limit if limit > 0 else 2000)])}
    if op in ("write", "edit"):
        content = req.get("Content", "")
        if op == "edit":
            content = read_file(name).decode("utf-8")
            old, new = req.get("OldString", ""), req.get("NewString", "")
            count = content.count(old)
            if not old or old == new or count == 0 or (not req.get("ReplaceAll") and count != 1):
                raise ValueError("old string must match uniquely, or set ReplaceAll")
            content = content.replace(old, new, -1 if req.get("ReplaceAll") else 1)
        data = content.encode("utf-8")
        if len(data) > MAX_TEXT:
            raise ValueError("text exceeds limit")
        with open_file(name, write=True) as f:
            f.write(data)
        return None
    if op == "ls":
        return list(entries(name))
    if op in ("glob", "grep"):
        result = []
        pattern = req.get("Pattern", "")
        if not pattern:
            raise ValueError("pattern required")
        regex = re.compile(pattern, (re.I if req.get("CaseInsensitive") else 0) | (re.M if req.get("EnableMultiline") else 0)) if op == "grep" else None
        for item in entries(name, True):
            if len(result) >= MAX_FILES:
                break
            full = item["Path"]
            rel = full[len(name.rstrip("/")) + 1:] if name.startswith("/") else full.split("/", 2)[-1]
            if op == "glob":
                if fnmatch.fnmatch(rel, pattern) or (pattern.startswith("**/") and fnmatch.fnmatch(rel, pattern[3:])):
                    result.append(item)
                continue
            if item["IsDir"] or (req.get("Glob") and not fnmatch.fnmatch(rel, req["Glob"])):
                continue
            extensions = {"python": "py", "rust": "rs", "javascript": "js"}
            ft = req.get("FileType", "")
            if ft and not full.endswith("." + extensions.get(ft, ft)):
                continue
            try:
                lines = read_file(full).decode("utf-8").splitlines()
            except (UnicodeError, ValueError):
                continue
            emitted = set()
            for i, line in enumerate(lines):
                if regex.search(line):
                    for j in range(max(0, i - max(0, req.get("BeforeLines", 0))), min(len(lines), i + max(0, req.get("AfterLines", 0)) + 1)):
                        if j not in emitted and len(result) < MAX_FILES:
                            result.append({"Path": full, "Line": j + 1, "Content": lines[j]})
                            emitted.add(j)
        return result
    raise ValueError("unsupported file operation")


if __name__ == "__main__":
    try:
        raw = sys.stdin.buffer.read(MAX_BYTES * 2 + 1)
        if len(raw) > MAX_BYTES * 2:
            raise ValueError("request exceeds limit")
        value = dispatch(sys.argv[1], json.loads(raw))
        encoded = json.dumps(value, ensure_ascii=False).encode("utf-8")
        if len(encoded) > MAX_BYTES * 2:
            raise ValueError("response exceeds limit")
        sys.stdout.buffer.write(encoded)
    except Exception as error:
        print(type(error).__name__ + ": " + str(error), file=sys.stderr)
        sys.exit(1)
