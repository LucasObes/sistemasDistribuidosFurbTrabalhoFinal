"""Regressões de coordenação de escala; executar em Linux/Docker (flock)."""
import os
import tempfile
import threading
import unittest
from pathlib import Path
from unittest.mock import patch

os.environ.setdefault('AWS_ENDPOINT_URL', 'http://ministack:4566')

import provision
import scaling


class ScalingTests(unittest.TestCase):
    def test_manual_floor_expires_and_restoration_replaces_it(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(scaling, 'STATE', Path(directory) / 'state.json'):
            with patch.object(scaling.time, 'time', return_value=100):
                scaling.hold_manual_count(3)
                self.assertEqual(3, scaling.manual_floor())
                scaling.hold_manual_count(2)
                self.assertEqual(2, scaling.manual_floor())

            with patch.object(scaling.time, 'time', return_value=701):
                self.assertEqual(0, scaling.manual_floor())

    def test_manual_and_automatic_updates_cannot_hold_lock_together(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(scaling, 'LOCK', Path(directory) / 'lock'):
            entered = threading.Event()

            def contender():
                with scaling.scaling_lock():
                    entered.set()

            with scaling.scaling_lock():
                thread = threading.Thread(target=contender)
                thread.start()
                self.assertFalse(entered.wait(0.1))

            thread.join(timeout=2)
            self.assertTrue(entered.is_set())

    def test_ready_does_not_accept_reduced_desired_count(self):
        from unittest.mock import Mock

        ecs = Mock()
        ecs.describe_services.side_effect = [
            {'services': [{'serviceName': 'scanner', 'runningCount': 2, 'desiredCount': 2}]},
            {'services': [{'serviceName': 'scanner', 'runningCount': 3, 'desiredCount': 3}]},
        ]

        with patch.object(provision.time, 'sleep') as sleep:
            provision.wait_ready(ecs, ['scanner'], expected={'scanner': 3})

        self.assertEqual(2, ecs.describe_services.call_count)
        sleep.assert_called_once_with(0.5)


if __name__ == '__main__':
    unittest.main()
