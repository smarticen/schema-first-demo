import subprocess
import sys
import unittest
from pathlib import Path


class WorkerTest(unittest.TestCase):
    def run_worker(self, messages: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            [sys.executable, "-B", str(Path(__file__).with_name("main.py"))],
            input=messages,
            capture_output=True,
            text=True,
            timeout=5,
        )

    def test_preserves_order_until_eof(self):
        result = self.run_worker(" [1, 2]\nfalse")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, "[1,2]\nfalse\n")

    def test_stops_after_first_invalid_message(self):
        result = self.run_worker("1\n{\n3\n")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "1\n")
