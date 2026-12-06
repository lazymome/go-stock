"""Loopback-only static app and read-only local data API (stdlib only)."""
from __future__ import annotations

import json
import re
import sqlite3
from datetime import datetime, date
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlparse
from zoneinfo import ZoneInfo

from storage import SQLiteRepository
from flow_board import board_data

ROOT = Path(__file__).resolve().parent
DB_PATH = ROOT / "stock-research.sqlite3"


class ClosingConnection(sqlite3.Connection):
    def __exit__(self, exc_type, exc, tb):
        try:
            return super().__exit__(exc_type, exc, tb)
        finally:
            self.close()


def connect():
    db = sqlite3.connect(DB_PATH, timeout=10, factory=ClosingConnection)
    db.row_factory = sqlite3.Row
    return db


def ensure_watchlist():
    SQLiteRepository(DB_PATH)
    with connect() as db:
        db.execute("CREATE TABLE IF NOT EXISTS watchlist (code TEXT PRIMARY KEY, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)")


def status_data():
    ensure_watchlist()
    with connect() as db:
        latest = db.execute("SELECT * FROM collection_runs WHERE provider='baostock' ORDER BY id DESC LIMIT 1").fetchone()
        if not latest:
            return {"mode": "live", "provider": "BaoStock", "state": "not_collected", "freshness": None,
                    "coverage": "尚无已采集记录", "message": "请先运行 python collector.py --start YYYY-MM-DD"}
        expected = json.loads(latest["expected_codes"])
        received = db.execute("SELECT COUNT(DISTINCT code) FROM daily_bars WHERE provider=? AND date BETWEEN ? AND ?",
                              (latest["provider"], latest["start_date"], latest["end_date"])).fetchone()[0]
        quality = db.execute("SELECT code,fetch_status,rows_received FROM run_codes WHERE run_id=?", (latest["id"],)).fetchall()
        missing = [r["code"] for r in quality if r["fetch_status"] != "success" or r["rows_received"] == 0]
        coverage = max(0, len(expected) - len(missing)) / len(expected) * 100 if expected else 0
        status = latest["status"]
        state = "fresh" if status == "complete" else "incomplete" if status == "running" else status
        return {"mode": "live", "provider": "BaoStock", "state": state, "stale": status != "complete",
                "freshness": latest["finished_at"] or latest["started_at"], "as_of": latest["end_date"],
                "coverage": round(coverage, 2), "covered": received, "expected": len(expected),
                "run_id": latest["id"], "message": "全市场日线采集覆盖率；停牌证券需由来源结果明确确认"}


def summary_data():
    SQLiteRepository(DB_PATH)
    with connect() as db:
        latest = db.execute("SELECT MAX(date) FROM daily_bars WHERE provider='baostock'").fetchone()[0]
        if not latest:
            return {"mode": "live", "provider": "BaoStock", "as_of": None, "symbols": 0, "records": 0,
                    "amount": None, "message": "尚无行情数据"}
        row = db.execute("""SELECT COUNT(*) records, COUNT(amount) amount_rows, SUM(amount) amount,
                         SUM(CASE WHEN pct_change>0 THEN 1 ELSE 0 END) advances,
                         SUM(CASE WHEN pct_change<0 THEN 1 ELSE 0 END) declines,
                         SUM(CASE WHEN pct_change=0 THEN 1 ELSE 0 END) unchanged
                         FROM daily_bars WHERE provider='baostock' AND date=?""", (latest,)).fetchone()
        return {"mode": "live", "provider": "BaoStock", "as_of": latest, "symbols": row["records"],
                "records": row["records"], "amount_rows": row["amount_rows"], "amount": row["amount"],
                "advances": row["advances"], "declines": row["declines"], "unchanged": row["unchanged"]}


class Handler(BaseHTTPRequestHandler):
    server_version = "ZhiXingLocal/0.1"

    def _json(self, value, status=200):
        payload = json.dumps(value, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(payload)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/api/flow-board":
            try:
                from urllib.parse import parse_qs
                query = parse_qs(urlparse(self.path).query)
                values = query.get("date", [])
                if len(values) > 1:
                    raise ValueError("date 参数重复")
                return self._json(board_data(DB_PATH, values[0] if values else None))
            except ValueError as exc:
                return self._json({"error": str(exc)}, 400)
        if path == "/api/status":
            return self._json(status_data())
        if path == "/api/summary":
            return self._json(summary_data())
        if path == "/api/watchlist":
            with connect() as db:
                rows = db.execute("""SELECT w.code,b.date,b.close,b.pct_change FROM watchlist w
                    LEFT JOIN daily_bars b ON b.code=w.code AND b.provider='baostock'
                    WHERE b.date=(SELECT MAX(x.date) FROM daily_bars x WHERE x.provider='baostock') OR b.date IS NULL
                    ORDER BY w.code""").fetchall()
            return self._json({"mode": "live", "provider": "local SQLite", "as_of": max((r["date"] or "" for r in rows), default=None),
                               "items": [dict(r) for r in rows]})
        if path == "/favicon.ico":
            self.send_error(404)
            return
        target = (ROOT / ("index.html" if path == "/" else path.lstrip("/"))).resolve()
        if ROOT not in target.parents and target != ROOT:
            self.send_error(404)
            return
        if not target.is_file():
            self.send_error(404)
            return
        payload = target.read_bytes()
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8" if target.suffix == ".html" else "application/octet-stream")
        self.send_header("Content-Length", str(len(payload)))
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()
        self.wfile.write(payload)

    def do_POST(self):
        if urlparse(self.path).path != "/api/watchlist":
            return self._json({"error": "not found"}, 404)
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if size > 4096:
                return self._json({"error": "request too large"}, 413)
            payload = json.loads(self.rfile.read(size) or b"{}")
            code = str(payload.get("code", "")).strip().lower()
            if not re.fullmatch(r"(?:sh|sz|bj)\.\d{6}", code):
                return self._json({"error": "代码格式应为 sh.600000、sz.000001 或 bj.430047"}, 400)
            with connect() as db:
                db.execute("INSERT OR IGNORE INTO watchlist(code) VALUES(?)", (code,))
            return self._json({"ok": True, "code": code}, 201)
        except (ValueError, json.JSONDecodeError) as exc:
            return self._json({"error": str(exc)}, 400)

    def log_message(self, fmt, *args):
        print(f"[{datetime.now(ZoneInfo('Asia/Shanghai')).isoformat(timespec='seconds')}] {fmt % args}")


def main():
    import argparse
    parser = argparse.ArgumentParser(description="启动本机股票研究台（仅监听回环地址）")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument("--host", choices=["127.0.0.1", "::1"], default="127.0.0.1")
    args = parser.parse_args()
    SQLiteRepository(DB_PATH)
    ensure_watchlist()
    server = ThreadingHTTPServer((args.host, args.port), Handler)
    print(f"研究台已启动: http://{args.host}:{args.port}/ （仅本机可访问，Ctrl+C 停止）")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("正在关闭本地服务…")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()

