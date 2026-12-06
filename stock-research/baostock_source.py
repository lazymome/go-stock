"""Optional BaoStock adapter. Does not silently treat provider errors as empty data."""
from __future__ import annotations

from datetime import date
from typing import Any


def _collect(result: Any) -> list[dict[str, str]]:
    if str(getattr(result, "error_code", "0")) != "0":
        raise RuntimeError(f"BaoStock error {result.error_code}: {result.error_msg}")
    fields = list(result.fields)
    rows: list[dict[str, str]] = []
    while result.next():
        rows.append(dict(zip(fields, result.get_row_data())))
    return rows


class BaoStockSource:
    name = "baostock"

    def __init__(self, client: Any | None = None):
        if client is None:
            try:
                import baostock as client  # type: ignore[import-not-found]
            except ImportError as exc:
                raise RuntimeError("缺少可选依赖 baostock。请运行: python -m pip install -r requirements.txt") from exc
        self.client = client
        self.logged_in = False

    def __enter__(self):
        response = self.client.login()
        if str(getattr(response, "error_code", "0")) != "0":
            raise RuntimeError(f"BaoStock 登录失败: {response.error_msg}")
        self.logged_in = True
        return self

    def __exit__(self, *_):
        if self.logged_in:
            self.client.logout()

    def trade_dates(self, start: str, end: str) -> list[str]:
        rs = self.client.query_trade_dates(start_date=start, end_date=end)
        rows = _collect(rs)
        return [r["calendar_date"] for r in rows if r.get("is_trading_day") == "1"]

    def expected_codes(self, day: str) -> list[str] | None:
        """Return the provider's date-specific stock universe when the API supports it."""
        query = getattr(self.client, "query_all_stock", None)
        if query is None:
            return None
        result = query(day)
        rows = _collect(result)
        return [r.get("code", "") for r in rows if r.get("code")]

    def daily_bars(self, day: str) -> list[dict[str, Any]]:
        # BaoStock documents this endpoint as returning all A-share daily bars for a date.
        rs = self.client.query_daily_history_k_AStock(date=day)
        return _collect(rs)


def normalize_bar(row: dict[str, Any], provider: str = "baostock") -> dict[str, Any]:
    def number(key: str):
        raw = row.get(key)
        if raw in (None, ""):
            return None
        return float(raw)

    return {
        "provider": provider,
        "code": str(row.get("code", "")).strip().lower(),
        "date": str(row.get("date", ""))[:10],
        "open": number("open"), "high": number("high"), "low": number("low"),
        "close": number("close"), "preclose": number("preclose"),
        "volume": number("volume"), "amount": number("amount"),
        "adjustflag": row.get("adjustflag"), "tradestatus": row.get("tradestatus"),
        "is_st": row.get("isST"), "pct_change": number("pctChg"),
    }

