"""Coordena a escala manual e automática dentro do contêiner de infraestrutura."""
import fcntl
import json
import time
from contextlib import contextmanager
from pathlib import Path

STATE = Path('/tmp/streamhub-manual-scale.json')
LOCK = Path('/tmp/streamhub-scale.lock')


@contextmanager
def scaling_lock():
    with LOCK.open('a') as handle:
        fcntl.flock(handle, fcntl.LOCK_EX)

        try:
            yield
        finally:
            fcntl.flock(handle, fcntl.LOCK_UN)


def manual_floor():
    try:
        state = json.loads(STATE.read_text())
        return int(state['count']) if state['expires'] > time.time() else 0
    except (FileNotFoundError, ValueError, KeyError):
        return 0


def hold_manual_count(count):
    STATE.write_text(json.dumps({'count': count, 'expires': time.time() + 600}))
