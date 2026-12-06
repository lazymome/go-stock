import tempfile
import unittest
from pathlib import Path

from collector import collect_days
from storage import SQLiteRepository

DAY = "2026-11-25"


def row(code, close=10):
    return {"code": code, "date": DAY, "open": str(close - 1), "high": str(close + 1),
            "low": str(close - 2), "close": str(close), "volume": "100", "amount": "1000",
            "preclose": str(close - 1), "pctChg": "1", "isST": "0"}


class Source:
    def __init__(self, expected, rows, fail=False):
        self.expected, self.rows, self.fail = expected, rows, fail

    def expected_codes(self, day):
        return self.expected

    def daily_bars(self, day):
        if self.fail:
            raise TimeoutError("injected timeout")
        return self.rows


class CollectorTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.db = SQLiteRepository(Path(self.temp.name) / "bars.sqlite")

    def tearDown(self):
        self.temp.cleanup()

    def test_complete_batch_requires_universe_match_and_saves_amounts(self):
        result = collect_days(Source(["sh.600000", "sz.000001"], [row("sh.600000"), row("sz.000001", 12)]),
                              self.db, [DAY], min_rows=2)
        self.assertTrue(result["complete"])
        with self.db._connect() as conn:
            saved = conn.execute("SELECT COUNT(*),SUM(amount) FROM daily_bars").fetchone()
        self.assertEqual((saved[0], saved[1]), (2, 2000.0))

    def test_missing_code_marks_date_incomplete(self):
        result = collect_days(Source(["sh.600000", "sz.000001"], [row("sh.600000")]),
                              self.db, [DAY], min_rows=1)
        self.assertFalse(result["complete"])
        self.assertEqual(result["days"][0]["missing"], 1)

    def test_unknown_universe_never_claims_full_coverage(self):
        result = collect_days(Source(None, [row("sh.600000")]), self.db, [DAY], min_rows=1)
        self.assertFalse(result["complete"])
        self.assertIsNone(result["days"][0]["coverage_pct"])

    def test_provider_error_is_persisted_as_failed_run(self):
        result = collect_days(Source(["sh.600000"], [], fail=True), self.db, [DAY], min_rows=1)
        self.assertFalse(result["complete"])
        self.assertEqual(result["days"][0]["status"], "failed")
        self.assertEqual(result["days"][0]["quality"]["failures"], 1)


if __name__ == "__main__":
    unittest.main()
