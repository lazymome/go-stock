"""Small, transactional SQLite store for daily stock bars and collection state."""

from __future__ import annotations

import json
import math
import sqlite3
from contextlib import contextmanager
from collections.abc import Iterable, Mapping
from pathlib import Path
from typing import Any


_BAR_FIELDS = ("open", "high", "low", "close")


class SQLiteRepository:
    """Persist bars and resumable collection state using only stdlib SQLite."""

    def __init__(self, db_path: str | Path):
        self.db_path = str(db_path)
        self.initialize()

    @contextmanager
    def _connect(self):
        conn = sqlite3.connect(self.db_path, timeout=30)
        conn.row_factory = sqlite3.Row
        conn.execute("PRAGMA foreign_keys = ON")
        try:
            yield conn
            conn.commit()
        except BaseException:
            conn.rollback()
            raise
        finally:
            conn.close()

    def initialize(self) -> None:
        with self._connect() as conn:
            conn.executescript(
                """
                CREATE TABLE IF NOT EXISTS daily_bars (
                    provider TEXT NOT NULL, code TEXT NOT NULL, date TEXT NOT NULL,
                    open REAL NOT NULL, high REAL NOT NULL, low REAL NOT NULL,
                    close REAL NOT NULL, volume REAL, amount REAL, preclose REAL,
                    pct_change REAL, is_st TEXT, adjustflag TEXT, adjusted_close REAL,
                    PRIMARY KEY (provider, code, date)
                );
                CREATE TABLE IF NOT EXISTS collection_runs (
                    id INTEGER PRIMARY KEY, provider TEXT NOT NULL,
                    start_date TEXT NOT NULL, end_date TEXT NOT NULL,
                    expected_codes TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'running',
                    started_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    finished_at TEXT
                );
                CREATE TABLE IF NOT EXISTS run_codes (
                    run_id INTEGER NOT NULL REFERENCES collection_runs(id) ON DELETE CASCADE,
                    code TEXT NOT NULL, fetch_status TEXT NOT NULL DEFAULT 'pending',
                    rows_received INTEGER NOT NULL DEFAULT 0,
                    PRIMARY KEY (run_id, code)
                );
                CREATE TABLE IF NOT EXISTS range_checkpoints (
                    provider TEXT NOT NULL, code TEXT NOT NULL,
                    start_date TEXT NOT NULL, end_date TEXT NOT NULL,
                    last_date TEXT NOT NULL, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    PRIMARY KEY (provider, code, start_date, end_date)
                );
                CREATE TABLE IF NOT EXISTS collection_failures (
                    id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES collection_runs(id) ON DELETE CASCADE,
                    code TEXT NOT NULL, error TEXT NOT NULL,
                    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
                );
                CREATE TABLE IF NOT EXISTS data_quality_issues (
                    id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL REFERENCES collection_runs(id) ON DELETE CASCADE,
                    code TEXT NOT NULL, date TEXT, issue TEXT NOT NULL, detail TEXT
                );
                CREATE INDEX IF NOT EXISTS idx_bars_range ON daily_bars(provider, code, date);
                """
            )
            columns = {row[1] for row in conn.execute("PRAGMA table_info(daily_bars)")}
            for name, kind in (("amount", "REAL"), ("preclose", "REAL"), ("pct_change", "REAL"),
                               ("is_st", "TEXT"), ("adjustflag", "TEXT")):
                if name not in columns:
                    conn.execute(f"ALTER TABLE daily_bars ADD COLUMN {name} {kind}")

    def create_run(self, provider: str, start_date: str, end_date: str,
                   expected_codes: Iterable[str]) -> int:
        codes = sorted(set(expected_codes))
        if not provider or not start_date or not end_date or start_date > end_date:
            raise ValueError("provider and valid inclusive date range are required")
        with self._connect() as conn:
            cur = conn.execute(
                "INSERT INTO collection_runs(provider,start_date,end_date,expected_codes) VALUES(?,?,?,?)",
                (provider, start_date, end_date, json.dumps(codes)),
            )
            run_id = int(cur.lastrowid)
            conn.executemany("INSERT INTO run_codes(run_id,code) VALUES(?,?)",
                             ((run_id, code) for code in codes))
            return run_id

    def set_expected_codes(self, run_id: int, expected_codes: Iterable[str]) -> None:
        codes = sorted(set(expected_codes))
        with self._connect() as conn:
            run = conn.execute("SELECT status FROM collection_runs WHERE id=?", (run_id,)).fetchone()
            if run is None or run["status"] != "running":
                raise ValueError("expected codes can only be changed on a running run")
            progress = conn.execute("SELECT COUNT(*) FROM run_codes WHERE run_id=? AND fetch_status!='pending'", (run_id,)).fetchone()[0]
            if progress:
                raise ValueError("expected codes cannot change after recording progress")
            conn.execute("DELETE FROM run_codes WHERE run_id=?", (run_id,))
            conn.execute("UPDATE collection_runs SET expected_codes=? WHERE id=?", (json.dumps(codes), run_id))
            conn.executemany("INSERT INTO run_codes(run_id,code) VALUES(?,?)", ((run_id, code) for code in codes))

    def finish_run(self, run_id: int, status: str) -> None:
        if status not in {"incomplete", "failed"}:
            raise ValueError("status must be incomplete or failed")
        with self._connect() as conn:
            conn.execute("UPDATE collection_runs SET status=?,finished_at=CURRENT_TIMESTAMP WHERE id=? AND status='running'",
                         (status, run_id))

    @staticmethod
    def _valid_bar(bar: Mapping[str, Any]) -> tuple[bool, str | None]:
        date = bar.get("date")
        if not isinstance(date, str) or len(date) != 10:
            return False, "date must be YYYY-MM-DD"
        try:
            from datetime import date as date_type
            if date_type.fromisoformat(date).isoformat() != date:
                raise ValueError
        except ValueError:
            return False, "date must be a valid YYYY-MM-DD date"
        values: dict[str, float] = {}
        try:
            for name in _BAR_FIELDS:
                value = float(bar[name])
                if not math.isfinite(value):
                    raise ValueError
                values[name] = value
            for name in ("volume", "amount", "preclose", "pct_change", "adjusted_close"):
                if bar.get(name) is not None and not math.isfinite(float(bar[name])):
                    raise ValueError
        except (KeyError, TypeError, ValueError, OverflowError):
            return False, "OHLC values must be finite numbers; optional values must be finite"
        if values["high"] < max(values["open"], values["close"], values["low"]):
            return False, "high is below another OHLC value"
        if values["low"] > min(values["open"], values["close"], values["high"]):
            return False, "low is above another OHLC value"
        return True, None

    def record_success(self, run_id: int, code: str, bars: Iterable[Mapping[str, Any]]) -> int:
        """Atomically upsert valid observations and record invalid/duplicate input rows."""
        with self._connect() as conn:
            run = conn.execute("SELECT * FROM collection_runs WHERE id=?", (run_id,)).fetchone()
            if run is None:
                raise ValueError(f"unknown run_id: {run_id}")
            if run["status"] != "running":
                raise ValueError("cannot add fetch results to a non-running run")
            seen: set[str] = set()
            accepted = 0
            for bar in bars:
                date = bar.get("date") if isinstance(bar, Mapping) else None
                valid, reason = self._valid_bar(bar) if isinstance(bar, Mapping) else (False, "row must be a mapping")
                if valid and date < run["start_date"] or valid and date > run["end_date"]:
                    valid, reason = False, "date outside collection range"
                if valid and date in seen:
                    conn.execute("INSERT INTO data_quality_issues(run_id,code,date,issue,detail) VALUES(?,?,?,?,?)",
                                 (run_id, code, date, "duplicate", "duplicate date in fetch response"))
                    continue
                if not valid:
                    conn.execute("INSERT INTO data_quality_issues(run_id,code,date,issue,detail) VALUES(?,?,?,?,?)",
                                 (run_id, code, date if isinstance(date, str) else None, "invalid", reason))
                    continue
                seen.add(date)
                conn.execute(
                    """INSERT INTO daily_bars(provider,code,date,open,high,low,close,volume,amount,preclose,pct_change,is_st,adjustflag,adjusted_close)
                       VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(provider,code,date) DO UPDATE SET
                       open=excluded.open,high=excluded.high,low=excluded.low,close=excluded.close,
                       volume=excluded.volume,amount=excluded.amount,preclose=excluded.preclose,
                       pct_change=excluded.pct_change,is_st=excluded.is_st,adjustflag=excluded.adjustflag,
                       adjusted_close=excluded.adjusted_close""",
                    (run["provider"], code, date, float(bar["open"]), float(bar["high"]), float(bar["low"]),
                     float(bar["close"]), bar.get("volume"), bar.get("amount"), bar.get("preclose"),
                     bar.get("pct_change"), bar.get("is_st"), bar.get("adjustflag"), bar.get("adjusted_close")),
                )
                accepted += 1
            item = conn.execute("SELECT 1 FROM run_codes WHERE run_id=? AND code=?", (run_id, code)).fetchone()
            if item is None:
                raise ValueError(f"code {code!r} was not expected in run {run_id}")
            conn.execute("UPDATE run_codes SET fetch_status='success',rows_received=? WHERE run_id=? AND code=?",
                         (accepted, run_id, code))
            conn.execute("DELETE FROM collection_failures WHERE run_id=? AND code=?", (run_id, code))
            if seen:
                last_date = max(seen)
                conn.execute("""INSERT INTO range_checkpoints(provider,code,start_date,end_date,last_date)
                    VALUES(?,?,?,?,?) ON CONFLICT(provider,code,start_date,end_date) DO UPDATE SET
                    last_date=MAX(range_checkpoints.last_date,excluded.last_date),updated_at=CURRENT_TIMESTAMP""",
                    (run["provider"], code, run["start_date"], run["end_date"], last_date))
            return accepted

    def record_failure(self, run_id: int, code: str, error: str) -> None:
        with self._connect() as conn:
            item = conn.execute("SELECT 1 FROM run_codes WHERE run_id=? AND code=?", (run_id, code)).fetchone()
            if item is None:
                raise ValueError(f"code {code!r} was not expected in run {run_id}")
            conn.execute("UPDATE run_codes SET fetch_status='error' WHERE run_id=? AND code=?", (run_id, code))
            conn.execute("INSERT INTO collection_failures(run_id,code,error) VALUES(?,?,?)", (run_id, code, str(error)))

    def record_quality_issue(self, run_id: int, code: str, day: str | None, issue: str, detail: str = "") -> None:
        with self._connect() as conn:
            conn.execute("INSERT INTO data_quality_issues(run_id,code,date,issue,detail) VALUES(?,?,?,?,?)",
                         (run_id, code, day, issue, detail))

    def set_checkpoint(self, provider: str, code: str, start_date: str, end_date: str, last_date: str) -> None:
        if not start_date <= last_date <= end_date:
            raise ValueError("checkpoint date must be within the requested range")
        with self._connect() as conn:
            conn.execute("""INSERT INTO range_checkpoints(provider,code,start_date,end_date,last_date)
                VALUES(?,?,?,?,?) ON CONFLICT(provider,code,start_date,end_date) DO UPDATE SET
                last_date=MAX(range_checkpoints.last_date,excluded.last_date),updated_at=CURRENT_TIMESTAMP""",
                (provider, code, start_date, end_date, last_date))

    def get_checkpoint(self, provider: str, code: str, start_date: str, end_date: str) -> str | None:
        with self._connect() as conn:
            row = conn.execute("SELECT last_date FROM range_checkpoints WHERE provider=? AND code=? AND start_date=? AND end_date=?",
                               (provider, code, start_date, end_date)).fetchone()
            return row[0] if row else None

    def complete_run(self, run_id: int) -> None:
        report = self.quality_report(run_id)
        if not report["ready"]:
            raise ValueError("run is incomplete: expected universe, rows, and quality checks must all pass")
        with self._connect() as conn:
            conn.execute("UPDATE collection_runs SET status='complete',finished_at=CURRENT_TIMESTAMP WHERE id=? AND status='running'",
                         (run_id,))

    def quality_report(self, run_id: int) -> dict[str, Any]:
        with self._connect() as conn:
            run = conn.execute("SELECT * FROM collection_runs WHERE id=?", (run_id,)).fetchone()
            if run is None:
                raise ValueError(f"unknown run_id: {run_id}")
            codes = json.loads(run["expected_codes"])
            rows = conn.execute("SELECT code,fetch_status,rows_received FROM run_codes WHERE run_id=? ORDER BY code", (run_id,)).fetchall()
            fetch_missing = [r["code"] for r in rows if r["fetch_status"] != "success"]
            issues = conn.execute("SELECT issue,COUNT(*) AS n FROM data_quality_issues WHERE run_id=? GROUP BY issue", (run_id,)).fetchall()
            issue_counts = {r["issue"]: r["n"] for r in issues}
            bars = conn.execute("SELECT code,date FROM daily_bars WHERE provider=? AND date BETWEEN ? AND ?",
                                (run["provider"], run["start_date"], run["end_date"])).fetchall()
            actual_codes = {r["code"] for r in bars}
            missing = sorted(set(codes) - actual_codes)
            extra_issue_codes = conn.execute("SELECT DISTINCT code FROM data_quality_issues WHERE run_id=? AND issue='extra'", (run_id,)).fetchall()
            extra_codes = sorted((actual_codes - set(codes)) | {r[0] for r in extra_issue_codes})
            empty_success = [r["code"] for r in rows if r["fetch_status"] == "success" and r["rows_received"] == 0]
            failures = conn.execute("SELECT COUNT(*) FROM collection_failures WHERE run_id=?", (run_id,)).fetchone()[0]
            ready = (not fetch_missing and not missing and not extra_codes and not failures
                     and not issue_counts.get("duplicate", 0) and not issue_counts.get("invalid", 0)
                     and not issue_counts.get("extra", 0) and not empty_success)
            return {"run_id": run_id, "status": run["status"], "expected_codes": codes,
                    "missing_codes": missing, "extra_codes": extra_codes,
                    "fetch_missing_codes": fetch_missing,
                    "duplicate_rows": issue_counts.get("duplicate", 0), "invalid_rows": issue_counts.get("invalid", 0),
                    "failures": failures,
                    "empty_success_codes": empty_success,
                    "fetch_complete": not fetch_missing, "ready": ready,
                    "complete": ready and run["status"] == "complete"}
