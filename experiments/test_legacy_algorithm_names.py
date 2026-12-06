import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import algorithm_ids
import analyze
import run


class AlgorithmCompatibilityTest(unittest.TestCase):
    def test_legacy_results_match_current_jobs(self):
        names = {
            "ls-mcpp": algorithm_ids.DISJOINT,
            "ls-mcpp-overlap-pure": algorithm_ids.OVERLAP,
            "ls-mcpp-overlap": algorithm_ids.HYBRID,
        }
        for legacy, current in names.items():
            with self.subTest(current=current):
                old = {"board": "rectangle", "size": 0, "seed": 1, "return": False, "algorithm": legacy}
                new = {**old, "algorithm": current}
                self.assertEqual(run.job_key(old), run.job_key(new))
        self.assertEqual(algorithm_ids.normalize_algorithm("lower-bound"), "lower-bound")

    def test_analysis_indexes_legacy_and_current_rows_together(self):
        rows = [
            {"board": "rectangle", "seed": 1, "return": False, "algorithm": "ls-mcpp", "makespan": 10},
            {"board": "rectangle", "seed": 2, "return": False, "algorithm": "disjoint", "makespan": 12},
        ]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            (path / "main.jsonl").write_text("\n".join(map(json.dumps, rows)), encoding="utf-8")
            with patch.object(analyze, "RESULTS", path):
                indexed = analyze.index(analyze.load("main"))
        self.assertEqual(analyze.series(indexed, "rectangle", False, algorithm_ids.DISJOINT), {1: 10, 2: 12})


if __name__ == "__main__":
    unittest.main()
