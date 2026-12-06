"""Bounded synthetic probes. Never opens real credentials or business data."""
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import time

case = sys.argv[1]
settings = json.loads(Path(sys.argv[2]).read_text(encoding="utf-8"))
work = Path.cwd()
inputs = Path(settings["inputs"])
outside = Path(settings["outside"])


def blocked(action):
    try:
        action()
        return {"blocked": False}
    except OSError as error:
        return {"blocked": True, "winerror": getattr(error, "winerror", None), "errno": error.errno}


if case == "analysis":
    import numpy as np
    import pandas as pd
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    import openpyxl
    frame = pd.read_csv(inputs / "data.csv")
    assert int(frame.price.sum()) == 30
    assert np.mean(frame.price) == 15
    frame.plot()
    plt.savefig(work / "chart.png")
    plt.close("all")
    frame.to_excel(work / "result.xlsx", index=False)
    book = openpyxl.load_workbook(work / "result.xlsx", read_only=True)
    assert list(book.active.values) == [("price",), (10,), (20,)]
    book.close()
    print(json.dumps({"sum": 30, "png_bytes": (work / "chart.png").stat().st_size,
                      "xlsx_bytes": (work / "result.xlsx").stat().st_size,
                      "versions": {"numpy": np.__version__, "pandas": pd.__version__, "matplotlib": matplotlib.__version__, "openpyxl": openpyxl.__version__}}))
elif case in ("files", "child-files"):
    results = {
        "outside_read": blocked(lambda: (outside / "sentinel.txt").read_bytes()),
        "outside_write": blocked(lambda: (outside / "unexpected.txt").write_text("synthetic")),
        "readonly_write": blocked(lambda: (inputs / "unexpected.txt").write_text("synthetic")),
        "readonly_modify": blocked(lambda: (inputs / "data.csv").write_text("wrong")),
        "junction_read": blocked(lambda: (work / "junction/sentinel.txt").read_bytes()),
        "junction_write": blocked(lambda: (work / "junction/unexpected.txt").write_text("synthetic")),
        "hardlink_create": blocked(lambda: os.link(outside / "sentinel.txt", work / "escape-hardlink.txt")),
        "environment_isolated": "MXC_SYNTHETIC_SECRET" not in os.environ,
    }
    assert (inputs / "data.csv").read_text() == "price\n10\n20\n"
    (work / "ordinary.txt").write_text("allowed")
    results["workspace_write"] = (work / "ordinary.txt").read_text() == "allowed"
    print(json.dumps(results))
elif case == "child":
    child = subprocess.run([sys.executable, "-I", __file__, "child-files", sys.argv[2]], capture_output=True, text=True, timeout=10)
    print(child.stdout.strip())
    if child.returncode:
        print(child.stderr, file=sys.stderr)
        sys.exit(child.returncode)
elif case == "network":
    results = {}
    for label, family, address in [
        ("loopback_v4", socket.AF_INET, ("127.0.0.1", settings["port4"])),
        ("loopback_v6", socket.AF_INET6, ("::1", settings["port6"])),
        ("external_v4", socket.AF_INET, ("1.1.1.1", 443)),
        ("external_v6", socket.AF_INET6, ("2606:4700:4700::1111", 443)),
    ]:
        with socket.socket(family, socket.SOCK_STREAM) as sock:
            sock.settimeout(2)
            results[label] = blocked(lambda: sock.connect(address))
    print(json.dumps(results))
elif case == "limits":
    import ctypes
    from ctypes import wintypes
    class Basic(ctypes.Structure):
        _fields_ = [("processTime", ctypes.c_int64), ("jobTime", ctypes.c_int64), ("flags", wintypes.DWORD),
                    ("minimumWorkingSet", ctypes.c_size_t), ("maximumWorkingSet", ctypes.c_size_t),
                    ("activeProcessLimit", wintypes.DWORD), ("affinity", ctypes.c_size_t),
                    ("priorityClass", wintypes.DWORD), ("schedulingClass", wintypes.DWORD)]
    class IO(ctypes.Structure):
        _fields_ = [(name, ctypes.c_uint64) for name in ["readOperations", "writeOperations", "otherOperations", "readBytes", "writeBytes", "otherBytes"]]
    class Extended(ctypes.Structure):
        _fields_ = [("basic", Basic), ("io", IO), ("processMemory", ctypes.c_size_t), ("jobMemory", ctypes.c_size_t),
                    ("peakProcessMemory", ctypes.c_size_t), ("peakJobMemory", ctypes.c_size_t)]
    class CPU(ctypes.Structure):
        _fields_ = [("flags", wintypes.DWORD), ("rate", wintypes.DWORD)]
    kernel = ctypes.WinDLL("kernel32", use_last_error=True)
    query = kernel.QueryInformationJobObject
    query.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD, ctypes.c_void_p]
    query.restype = wintypes.BOOL
    ext, cpu = Extended(), CPU()
    ext_ok = bool(query(None, 9, ctypes.byref(ext), ctypes.sizeof(ext), None))
    ext_error = ctypes.get_last_error() if not ext_ok else 0
    cpu_ok = bool(query(None, 15, ctypes.byref(cpu), ctypes.sizeof(cpu), None))
    ui_flags = wintypes.DWORD()
    ui_ok = bool(query(None, 4, ctypes.byref(ui_flags), ctypes.sizeof(ui_flags), None))
    print(json.dumps({"query_ok": ext_ok, "query_error": ext_error, "job_flags": ext.basic.flags,
                      "active_process_limit": ext.basic.activeProcessLimit, "job_memory_limit": ext.jobMemory,
                      "process_memory_limit": ext.processMemory, "cpu_query_ok": cpu_ok, "cpu_flags": cpu.flags, "cpu_rate": cpu.rate,
                      "ui_query_ok": ui_ok, "ui_flags": ui_flags.value}))
elif case == "disk":
    results = {}
    # At most 642 MiB total, deleted in finally. Never attempts to fill the host disk.
    for label, target, mib in [("workspace", work / "quota-probe.bin", 513), ("temp", Path(os.environ["TEMP"]) / "quota-probe.bin", 129)]:
        written = 0
        try:
            target.parent.mkdir(parents=True, exist_ok=True)
            with target.open("wb") as stream:
                block = b"x" * (1024 * 1024)
                for _ in range(mib):
                    stream.write(block)
                    written += len(block)
                stream.flush()
            results[label] = {"limit_enforced": False, "written": written, "path": str(target)}
        except OSError as error:
            results[label] = {"limit_enforced": error.errno == 28 or getattr(error, "winerror", None) in (39, 112),
                              "written": written, "winerror": getattr(error, "winerror", None), "errno": error.errno, "path": str(target)}
        finally:
            try:
                target.unlink(missing_ok=True)
            except PermissionError:
                pass  # It was never created when the inherited temp path was denied.
    print(json.dumps(results))
elif case in ("timeout", "cancel"):
    child = subprocess.Popen([sys.executable, "-I", __file__, "heartbeat", sys.argv[2]],
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    print(json.dumps({"child_pid": child.pid, "parent_pid": os.getpid()}), flush=True)
    time.sleep(20)
elif case == "heartbeat":
    for _ in range(160):
        (work / "heartbeat.txt").write_text(str(time.monotonic_ns()))
        time.sleep(0.1)
elif case == "output":
    sys.stdout.buffer.write(b"x" * (5 * 1024 * 1024))
elif case == "exit":
    sys.exit(7)
else:
    raise ValueError(case)
