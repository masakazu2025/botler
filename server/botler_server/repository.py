"""run の置き場。今はメモリだけ（あとで DB に替える）。"""

import copy
import threading

from .models import RunRecord


class InMemoryRunRepository:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._runs: dict[str, RunRecord] = {}

    def add(self, run: RunRecord) -> None:
        with self._lock:
            self._runs[run.run_id] = copy.deepcopy(run)

    def get(self, run_id: str) -> RunRecord | None:
        with self._lock:
            run = self._runs.get(run_id)
            return copy.deepcopy(run) if run else None

    def set_run_state(self, run_id: str, state: str) -> None:
        with self._lock:
            self._runs[run_id].state = state

    def update_step(
        self, run_id: str, index: int, state: str, text: str | None = None, error: str | None = None
    ) -> None:
        with self._lock:
            step = self._runs[run_id].steps[index - 1]
            step.state = state
            if text is not None:
                step.text = text
            step.error = error
