"""Data-quality and transaction tests for storage.SQLiteRepository."""

import tempfile
import unittest
from pathlib import Path

from storage import SQLiteRepository


def bar(day="2026-11-20", close=10.0):
    return {"date": day, "open": close, "high": close + 1, "low": close - 1,
            "close": close, "volume": 100}


class SQLiteRepositoryTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.repo = SQLiteRepository(Path(self.temp.name) / "bars.sqlite")

    def tearDown(self):
        self.temp.cleanup()

    def run_for(self, codes=("AAA",), start="2026-11-20", end="2026-11-20"):
        return self.repo.create_run("test-provider", start, end, codes)

    def test_idempotent_import_upserts_existing_key(self):
        run_id = self.run_for()
        self.assertEqual(self.repo.record_success(run_id, "AAA", [bar(close=10)]), 1)
        self.assertEqual(self.repo.record_success(run_id, "AAA", [bar(close=12)]), 1)
        with self.repo._connect() as conn:
            rows = conn.execute("SELECT COUNT(*), close FROM daily_bars WHERE provider='test-provider' AND code='AAA'").fetchone()
        self.assertEqual(rows[0], 1)
        self.assertEqual(rows[1], 12)

    def test_keyed_reconciliation_catches_missing_and_extra_at_same_count(self):
        old_run = self.run_for(("BBB",))
        self.repo.record_success(old_run, "BBB", [bar()])
        run_id = self.run_for(("AAA",))
        self.repo.record_success(run_id, "AAA", [])  # successful fetch, but no rows
        report = self.repo.quality_report(run_id)
        self.assertEqual(report["missing_codes"], ["AAA"])
        self.assertEqual(report["extra_codes"], ["BBB"])
        self.assertEqual(len(report["expected_codes"]), 1)
        self.assertEqual(len({"AAA", "BBB"}), 2)

    def test_partial_fetch_cannot_be_marked_complete(self):
        run_id = self.run_for(("AAA", "BBB"))
        self.repo.record_success(run_id, "AAA", [bar()])
        report = self.repo.quality_report(run_id)
        self.assertEqual(report["missing_codes"], ["BBB"])
        self.assertEqual(report["fetch_missing_codes"], ["BBB"])
        with self.assertRaises(ValueError):
            self.repo.complete_run(run_id)
        self.repo.record_failure(run_id, "BBB", "timeout")
        self.assertEqual(self.repo.quality_report(run_id)["failures"], 1)

    def test_checkpoint_resume_is_monotonic(self):
        self.repo.set_checkpoint("p", "AAA", "2026-11-01", "2026-11-30", "2026-11-10")
        self.repo.set_checkpoint("p", "AAA", "2026-11-01", "2026-11-30", "2026-11-08")
        self.assertEqual(self.repo.get_checkpoint("p", "AAA", "2026-11-01", "2026-11-30"), "2026-11-10")
        run_id = self.run_for(start="2026-11-01", end="2026-11-30")
        self.repo.record_success(run_id, "AAA", [bar("2026-11-15")])
        self.assertEqual(self.repo.get_checkpoint("test-provider", "AAA", "2026-11-01", "2026-11-30"), "2026-11-15")

    def test_injected_iterator_exception_rolls_back_bars_issues_and_progress(self):
        run_id = self.run_for()

        def broken_rows():
            yield bar()
            raise RuntimeError("injected failure")

        with self.assertRaisesRegex(RuntimeError, "injected failure"):
            self.repo.record_success(run_id, "AAA", broken_rows())
        with self.repo._connect() as conn:
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM daily_bars").fetchone()[0], 0)
            self.assertEqual(conn.execute("SELECT COUNT(*) FROM data_quality_issues").fetchone()[0], 0)
            self.assertEqual(conn.execute("SELECT fetch_status FROM run_codes WHERE run_id=?", (run_id,)).fetchone()[0], "pending")
        self.assertIsNone(self.repo.get_checkpoint("test-provider", "AAA", "2026-11-20", "2026-11-20"))

    def test_empty_success_is_distinct_from_fetch_error(self):
        run_id = self.run_for(("AAA", "BBB"))
        self.repo.record_success(run_id, "AAA", [])
        self.repo.record_failure(run_id, "BBB", "network down")
        report = self.repo.quality_report(run_id)
        self.assertEqual(report["empty_success_codes"], ["AAA"])
        self.assertEqual(report["failures"], 1)
        self.assertEqual(report["missing_codes"], ["AAA", "BBB"])
        self.assertEqual(report["fetch_missing_codes"], ["BBB"])

    def test_duplicate_and_invalid_rows_are_counted(self):
        run_id = self.run_for()
        invalid = {"date": "2026-11-20", "open": 1, "high": 1, "low": 2, "close": 1}
        self.repo.record_success(run_id, "AAA", [bar(), bar(), invalid])
        report = self.repo.quality_report(run_id)
        self.assertEqual(report["duplicate_rows"], 1)
        self.assertEqual(report["invalid_rows"], 1)

    def test_empty_success_cannot_pass_completeness_gate(self):
        run_id = self.run_for(("AAA",))
        self.repo.record_success(run_id, "AAA", [])
        self.assertFalse(self.repo.quality_report(run_id)["ready"])
        with self.assertRaises(ValueError):
            self.repo.complete_run(run_id)

    def test_quality_issues_block_run_completion(self):
        run_id = self.run_for(("AAA",))
        self.repo.record_success(run_id, "AAA", [bar()])
        self.repo.record_quality_issue(run_id, "__batch__", "2026-11-20", "invalid", "too few rows")
        self.assertFalse(self.repo.quality_report(run_id)["ready"])


if __name__ == "__main__":
    unittest.main()
