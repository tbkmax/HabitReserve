import json
import threading
import unittest

from time_bank_tracker.api import TimeBankAPI


class APIEventTests(unittest.TestCase):
    def test_state_events_reads_state_and_ignores_keepalive(self):
        payload = {
            "balance_seconds": 12,
            "mode": "idle",
            "activity_mode": "working",
            "activity_elapsed_seconds": 7,
            "version": 3,
        }
        lines = [
            b": keep-alive\n",
            b"\n",
            b"event: state\n",
            f"data: {json.dumps(payload)}\n".encode(),
            b"\n",
        ]

        states = list(TimeBankAPI._state_events(lines, threading.Event()))

        self.assertEqual(len(states), 1)
        self.assertEqual(states[0].mode, "idle")
        self.assertEqual(states[0].activity_mode, "working")
        self.assertEqual(states[0].version, 3)

    def test_state_events_stops_before_consuming_more_lines(self):
        stopped = threading.Event()
        stopped.set()

        self.assertEqual(
            list(TimeBankAPI._state_events([b"event: state\n"], stopped)),
            [],
        )


if __name__ == "__main__":
    unittest.main()
