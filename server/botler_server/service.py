"""シナリオ（STEP の並び）を流す処理のすべて。flask を import しない。"""

import logging
import random
import threading
import time
from collections.abc import Callable
from datetime import datetime
from typing import Any, Protocol

from .button_finder import ButtonFinder
from .click_button import ButtonClicker, FontMemo
from .config import ClickButtonConfig
from .errors import AgentError, NotFoundError
from .models import (
    TOOL_CLICK_BUTTON,
    TOOL_WAIT,
    CreateRunRequest,
    CreateRunResponse,
    ResultMessage,
    RunRecord,
    RunView,
    StepRecord,
    StepView,
)
from .repository import InMemoryRunRepository

log = logging.getLogger("botler_server")


class AgentGateway(Protocol):
    def send(self, command_id: str, tool: str, arguments: dict[str, Any]) -> None: ...


def _spawn_thread(fn: Callable[[], None]) -> None:
    threading.Thread(target=fn, daemon=True).start()


def new_run_id() -> str:
    now = datetime.now()
    suffix = "".join(random.choices("abcdefghijklmnopqrstuvwxyz0123456789", k=4))
    return f"{now:%Y%m%d-%H%M%S}.{now.microsecond // 1000:03d}-{suffix}"


class RunService:
    def __init__(
        self,
        repository: InMemoryRunRepository,
        agent: AgentGateway,
        step_timeout_s: float,
        spawn: Callable[[Callable[[], None]], None] = _spawn_thread,
        sleep: Callable[[float], None] = time.sleep,
        id_factory: Callable[[], str] = new_run_id,
        finder: ButtonFinder | None = None,
        click_button: ClickButtonConfig | None = None,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self._repo = repository
        self._agent = agent
        self._timeout = step_timeout_s
        self._spawn = spawn
        self._sleep = sleep
        self._id_factory = id_factory
        self._lock = threading.Lock()
        self._waiters: dict[str, tuple[threading.Event, list[ResultMessage]]] = {}
        self._clicker = (
            ButtonClicker(
                self._call_agent, finder, click_button or ClickButtonConfig(), sleep, clock
            )
            if finder is not None
            else None
        )

    def start_run(self, req: CreateRunRequest) -> CreateRunResponse:
        run_id = self._id_factory()
        steps = [
            StepRecord(i, f"{run_id}-{i:02d}", s.tool, s.arguments)
            for i, s in enumerate(req.steps, start=1)
        ]
        self._repo.add(RunRecord(run_id, "running", steps))
        self._spawn(lambda: self._execute(run_id))
        return CreateRunResponse(run_id)

    def get_run(self, run_id: str) -> RunView:
        run = self._repo.get(run_id)
        if run is None:
            raise NotFoundError(f"run {run_id} は見つからない")
        return RunView(
            run.run_id,
            run.state,
            [StepView(s.index, s.tool, s.arguments, s.state, s.text, s.error) for s in run.steps],
        )

    def receive_result(self, msg: ResultMessage) -> bool:
        """Agent からの結果。待っている STEP があれば起こす。知らない id は False。"""
        with self._lock:
            waiter = self._waiters.get(msg.id)
        if waiter is None:
            log.warning("知らない結果 id を受けた: %s", msg.id)
            return False
        event, box = waiter
        box.append(msg)
        event.set()
        return True

    def _execute(self, run_id: str) -> None:
        run = self._repo.get(run_id)
        assert run is not None
        fonts: FontMemo = {}  # click_button が決めたフォント。この run の間だけ覚える
        names = list(
            dict.fromkeys(s.arguments["name"] for s in run.steps if s.tool == TOOL_CLICK_BUTTON)
        )
        for step in run.steps:
            self._repo.update_step(run_id, step.index, "running")
            error, text = self._run_step(step, fonts, names)
            if error is not None:
                self._repo.update_step(run_id, step.index, "failed", text, error)
                for rest in run.steps[step.index :]:
                    self._repo.update_step(run_id, rest.index, "skipped")
                self._repo.set_run_state(run_id, "failed")
                return
            self._repo.update_step(run_id, step.index, "succeeded", text)
        self._repo.set_run_state(run_id, "succeeded")

    def _run_step(
        self, step: StepRecord, fonts: FontMemo, names: list[str]
    ) -> tuple[str | None, str]:
        """(error, text)。error が None なら成功。"""
        if step.tool == TOOL_WAIT:
            self._sleep(step.arguments["ms"] / 1000)
            return None, ""
        if step.tool == TOOL_CLICK_BUTTON:
            if self._clicker is None:
                return "この Server では click_button を使えない", ""
            return self._clicker.run(step, fonts, names)
        msg, error = self._call_agent(step.command_id, step.tool, step.arguments)
        if error is not None:
            return error, ""
        assert msg is not None
        if msg.is_error:
            return msg.text or "Agent が失敗を返した", msg.text
        return None, msg.text

    def _call_agent(
        self, command_id: str, tool: str, arguments: dict[str, Any]
    ) -> tuple[ResultMessage | None, str | None]:
        """Agent に 1 つ送り、結果を待つ。(結果, None) か (None, 送れない・時間切れの理由)。"""
        event = threading.Event()
        box: list[ResultMessage] = []
        with self._lock:
            self._waiters[command_id] = (event, box)
        try:
            try:
                self._agent.send(command_id, tool, arguments)
            except AgentError as e:
                return None, str(e)
            if not event.wait(self._timeout):
                return None, f"結果が {self._timeout:g} 秒以内に届かなかった"
            return box[0], None
        finally:
            with self._lock:
                self._waiters.pop(command_id, None)
