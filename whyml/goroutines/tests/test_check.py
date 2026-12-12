import json
import unittest

from scripts.check import answers, inventory, summarize


class VerificationTests(unittest.TestCase):
    def record(self, status):
        return json.dumps({"term": {"goal_name": "step'vc"},
                           "prover-result": {"answer": status, "time": 0.01,
                                             "status": "exited with status 0"}})

    def test_inventory(self):
        spec = inventory("step'vc=2")
        one = self.record("Valid")
        self.assertEqual(len(answers(one + one, spec)), 2)
        for raw in ("", one, one * 3, one + "broken", one + one.replace("step", "fake")):
            with self.assertRaises(ValueError):
                answers(raw, spec)

    def test_portfolio(self):
        for status in ("Timeout", "Unknown", "Failure", "Invalid"):
            attempts = {1: [("z3", status, 1)]}
            self.assertEqual(summarize(attempts)[0], [1])
            attempts[1].append(("cvc5", "Valid", 1))
            self.assertEqual(summarize(attempts)[0], [])
            self.assertEqual(summarize(attempts)[1].total(), 2)
