"""Resumable, quality-gated daily-bar collection CLI."""
from __future__ import annotations

import argparse
import json
from collections import defaultdict
from datetime import date, datetime, timedelta
from pathlib import Path
from zoneinfo import ZoneInfo
from typing import Any

from baostock_source import BaoStockSource, normalize_bar
from storage import SQLiteRepository

DEFAULT_DB = Path(__file__).with_name("stock-research.sqlite3")
MIN_ROWS = 1000
PROVIDER = "baostock"


def collect_days(source: Any, db: SQLiteRepository, days: list[str], min_rows: int = MIN_ROWS) -> dict[str, Any]:
    report: dict[str, Any] = {"complete": True, "days": [], "inserted": 0}
    for day in days:
        run_id = db.create_run(PROVIDER, day, day, ["__collection_pending__"])
        universe_verified = False
        try:
            expected = source.expected_codes(day)
            universe_verified = expected is not None
            expected_codes = sorted(set(expected or []))
            if universe_verified:
                db.set_expected_codes(run_id, expected_codes)
            rows = [normalize_bar(row) for row in source.daily_bars(day)]
            by_code: dict[str, list[dict[str, Any]]] = defaultdict(list)
            for row in rows:
                by_code[row["code"]].append(row)
            if not universe_verified:
                expected_codes = sorted(set(by_code.keys()))
                db.set_expected_codes(run_id, [*expected_codes, "__universe_unverified__"])
            inserted = 0
            for code in expected_codes:
                code_rows = by_code.pop(code, [])
                inserted += db.record_success(run_id, code, code_rows)
            for extra in sorted(by_code):
                db.record_quality_issue(run_id, extra, day, "extra", "返回证券不在该交易日预期证券范围内")
            if not universe_verified:
                db.record_failure(run_id, "__universe_unverified__", "数据源未提供独立的该日证券范围，无法证明全量完整")
            if len(rows) < min_rows:
                db.record_quality_issue(run_id, "__batch__", day, "invalid", f"批次记录数 {len(rows)} 低于安全下限 {min_rows}")
            if not rows:
                db.record_quality_issue(run_id, "__batch__", day, "invalid", "交易日接口返回空集")
            quality = db.quality_report(run_id)
            complete = bool(quality["ready"] and len(rows) >= min_rows)
            if complete:
                db.complete_run(run_id)
                status = "complete"
            else:
                db.finish_run(run_id, "incomplete")
                status = "incomplete"
            entry = {"date": day, "status": status, "rows": len(rows), "expected": len(expected_codes),
                     "coverage_pct": round(100 * (len(expected_codes) - len(quality["missing_codes"])) / len(expected_codes), 2) if universe_verified and expected_codes else None,
                     "missing": len(quality["missing_codes"]), "extra": len(quality["extra_codes"]),
                     "duplicate_rows": quality["duplicate_rows"], "invalid_rows": quality["invalid_rows"],
                     "universe_verified": universe_verified, "run_id": run_id}
            if not complete:
                entry["quality"] = quality
            report["days"].append(entry)
            report["inserted"] += inserted
            report["complete"] &= complete
        except Exception as exc:
            quality = db.quality_report(run_id)
            for code in quality["fetch_missing_codes"]:
                db.record_failure(run_id, code, f"{type(exc).__name__}: {exc}")
            db.finish_run(run_id, "failed")
            entry = {"date": day, "status": "failed", "errors": [f"{type(exc).__name__}: {exc}"], "run_id": run_id,
                     "universe_verified": universe_verified, "quality": db.quality_report(run_id)}
            report["days"].append(entry)
            report["complete"] = False
    return report


def main() -> None:
    sh_today = datetime.now(ZoneInfo("Asia/Shanghai")).date()
    parser = argparse.ArgumentParser(description="BaoStock 全市场 A 股日线回补与增量采集")
    parser.add_argument("--db", type=Path, default=DEFAULT_DB)
    parser.add_argument("--start", help="起始日 YYYY-MM-DD；省略时回看 14 天以补近端缺口")
    parser.add_argument("--end", default=sh_today.isoformat(), help="结束日，默认上海本地日期")
    parser.add_argument("--min-rows", type=int, default=MIN_ROWS, help=argparse.SUPPRESS)
    args = parser.parse_args()
    start = args.start or (date.fromisoformat(args.end) - timedelta(days=14)).isoformat()
    db = SQLiteRepository(args.db)
    with BaoStockSource() as source:
        days = source.trade_dates(start, args.end)
        result = collect_days(source, db, days, args.min_rows)
    print(json.dumps(result, ensure_ascii=False, indent=2))
    raise SystemExit(0 if result["complete"] else 2)


if __name__ == "__main__":
    main()
