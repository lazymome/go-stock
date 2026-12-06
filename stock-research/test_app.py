import tempfile
import unittest
from pathlib import Path

import app
from storage import SQLiteRepository


class LocalApiDataTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.old_path = app.DB_PATH
        app.DB_PATH = Path(self.temp.name) / "app.sqlite"

    def tearDown(self):
        app.DB_PATH = self.old_path
        self.temp.cleanup()

    def test_empty_database_reports_no_snapshot_without_fabricating_values(self):
        summary = app.summary_data()
        self.assertIsNone(summary["as_of"])
        self.assertEqual(summary["symbols"], 0)
        self.assertIsNone(summary["amount"])
        self.assertEqual(app.status_data()["state"], "not_collected")

    def test_live_summary_and_coverage_are_derived_from_sqlite(self):
        repo = SQLiteRepository(app.DB_PATH)
        run = repo.create_run("baostock", "2026-11-25", "2026-11-25", ["sh.600000"])
        repo.record_success(run, "sh.600000", [{"date": "2026-11-25", "open": 9, "high": 11,
                            "low": 8, "close": 10, "volume": 100, "amount": 1200,
                            "preclose": 9, "pct_change": 11.11}])
        repo.complete_run(run)
        summary = app.summary_data()
        status = app.status_data()
        self.assertEqual(summary["as_of"], "2026-11-25")
        self.assertEqual(summary["symbols"], 1)
        self.assertEqual(summary["amount"], 1200)
        self.assertEqual(status["coverage"], 100)
        self.assertEqual(status["state"], "fresh")


if __name__ == "__main__":
    unittest.main()
