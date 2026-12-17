"""シナリオ（STEP の並び）を流す処理のすべて。flask を import しない。"""

import hmac
import logging
import random
import threading
import time
from collections.abc import Callable
from datetime import datetime
from typing import Any, Protocol

from .button_finder import ButtonFinder
from .click_button import ButtonClicker, CallAgent, FontMemo
from .config import ClickButtonConfig
from .errors import AgentError, InvalidRequestError, NotFoundError, UnauthorizedError
from .models import (
    TOOL_CLICK_BUTTON,
    TOOL_WAIT,
    AgentMessage,
    CreateRunRequest,
    CreateRunResponse,
    ResultMessage,
    RunRecord,
    RunView,
    StepRecord,
    StepSpec,
    StepView,
    Terminal,
)
from .repository import InMemoryRunRepository
from .terminal_service import TerminalService

log = logging.getLogger("botler_server")


class AgentGateway(Protocol):
    def send(self, command_id: str, tool: str, arguments: dict[str, Any]) -> None: ...


# 端末を受けて、その端末の Agent に送るもの（agent_url・token で作る）を返す
AgentFactory = Callable[[Terminal], AgentGateway]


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
        terminals: TerminalService,
        agent_factory: AgentFactory,
        step_timeout_s: float,
        spawn: Callable[[Callable[[], None]], None] = _spawn_thread,
        sleep: Callable[[float], None] = time.sleep,
        id_factory: Callable[[], str] = new_run_id,
        finder: ButtonFinder | None = None,
        click_button: ClickButtonConfig | None = None,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self._repo = repository
        self._terminals = terminals
        self._agent_factory = agent_factory
        self._timeout = step_timeout_s
        self._spawn = spawn
        self._sleep = sleep
        self._id_factory = id_factory
        self._lock = threading.Lock()
        # command_id → (待つ Event, 結果の入れ物, 結果を送ってよい端末の token)
        self._waiters: dict[str, tuple[threading.Event, list[ResultMessage], str]] = {}
        self._finder = finder
        self._click_cfg = click_button or ClickButtonConfig()
        self._clock = clock

    def start_run(self, req: CreateRunRequest) -> CreateRunResponse:
        terminal = self._terminals.get_terminal(req.terminal_id)  # なければ NotFoundError
        specs = [self._resolve_key_name(i, s, terminal) for i, s in enumerate(req.steps, start=1)]
        run_id = self._id_factory()
        steps = [
            StepRecord(i, f"{run_id}-{i:02d}", s.tool, s.arguments)
            for i, s in enumerate(specs, start=1)
        ]
        self._repo.add(RunRecord(run_id, "running", terminal.terminal_id, steps))
        self._spawn(lambda: self._execute(run_id, terminal))
        return CreateRunResponse(run_id)

    @staticmethod
    def _resolve_key_name(n: int, step: StepSpec, terminal: Terminal) -> StepSpec:
        """press_key の name（キー名）を、その端末のキーマップで VK 文字列（key）に置き換える。"""
        if step.tool != "press_key" or "name" not in step.arguments:
            return step
        name = step.arguments["name"]
        where = f"steps[{n}]: press_key の name {name!r}"
        screen = step.arguments.get("screen")
        if screen is not None:
            screens = {e.screen for e in terminal.screen_keymap}
            if screen not in screens:
                raise InvalidRequestError(
                    f"steps[{n}]: press_key の screen {screen!r} は端末 {terminal.name} の"
                    "キーマップにない"
                )
            hit = next(
                (e for e in terminal.screen_keymap if e.screen == screen and e.name == name), None
            )
            if hit is None:
                raise InvalidRequestError(
                    f"{where} は端末 {terminal.name} の画面 {screen!r} のキーマップにない"
                )
            return StepSpec(step.tool, {"key": hit.key})
        entry = next((e for e in terminal.keymap if e.name == name), None)
        if entry is None:
            raise InvalidRequestError(f"{where} は端末 {terminal.name} のキーマップにない")
        if entry.conflict or entry.key is None:
            raise InvalidRequestError(
                f"{where} は画面をまたいで割り当てが違う（重なり）。"
                "arguments.screen で画面を指定する"
            )
        return StepSpec(step.tool, {"key": entry.key})

    def get_run(self, run_id: str) -> RunView:
        run = self._repo.get(run_id)
        if run is None:
            raise NotFoundError(f"run {run_id} は見つからない")
        return RunView(
            run.run_id,
            run.state,
            run.terminal_id,
            [StepView(s.index, s.tool, s.arguments, s.state, s.text, s.error) for s in run.steps],
        )

    def authenticate_results(self, bearer: str) -> bool:
        """/results の Bearer が、端末か、結果を待っている run の端末の token か。"""
        with self._lock:
            tokens = [w[2] for w in self._waiters.values()]
        tokens += self._terminals.tokens()
        return any(hmac.compare_digest(bearer.encode(), t.encode()) for t in tokens)

    def receive_result(self, msg: AgentMessage, bearer: str) -> bool:
        """Agent からの通知。待っている STEP があれば起こす。知らない id は False。

        待っている STEP の端末の token でなければ UnauthorizedError。
        type が started なら、結果ではなく起動の知らせ。ログに出して True を返す。
        """
        if msg.result is None:
            terminal = self._terminals.find_by_token(bearer)
            if terminal is None:
                log.info("端末不明の Agent が起動した（version %s）", msg.agent_version)
            else:
                log.info("端末 %s（%s）の Agent が起動した", terminal.name, terminal.terminal_id)
            return True
        result = msg.result
        with self._lock:
            waiter = self._waiters.get(result.id)
        if waiter is None:
            log.warning("知らない結果 id を受けた: %s", result.id)
            return False
        event, box, token = waiter
        if not hmac.compare_digest(bearer.encode(), token.encode()):
            raise UnauthorizedError("この結果を送ってよい端末のトークンでない")
        box.append(result)
        event.set()
        return True

    def _execute(self, run_id: str, terminal: Terminal) -> None:
        run = self._repo.get(run_id)
        assert run is not None
        agent = self._agent_factory(terminal)
        token = terminal.token

        def call(
            command_id: str, tool: str, arguments: dict[str, Any]
        ) -> tuple[ResultMessage | None, str | None]:
            return self._call_agent(agent, token, command_id, tool, arguments)

        clicker = (
            ButtonClicker(call, self._finder, self._click_cfg, self._sleep, self._clock)
            if self._finder is not None
            else None
        )
        fonts: FontMemo = {}  # click_button が決めたフォント。この run の間だけ覚える
        names = list(
            dict.fromkeys(s.arguments["name"] for s in run.steps if s.tool == TOOL_CLICK_BUTTON)
        )
        for step in run.steps:
            self._repo.update_step(run_id, step.index, "running")
            error, text = self._run_step(step, fonts, names, call, clicker)
            if error is not None:
                self._repo.update_step(run_id, step.index, "failed", text, error)
                for rest in run.steps[step.index :]:
                    self._repo.update_step(run_id, rest.index, "skipped")
                self._repo.set_run_state(run_id, "failed")
                return
            self._repo.update_step(run_id, step.index, "succeeded", text)
        self._repo.set_run_state(run_id, "succeeded")

    def _run_step(
        self,
        step: StepRecord,
        fonts: FontMemo,
        names: list[str],
        call: CallAgent,
        clicker: ButtonClicker | None,
    ) -> tuple[str | None, str]:
        """(error, text)。error が None なら成功。"""
        if step.tool == TOOL_WAIT:
            self._sleep(step.arguments["ms"] / 1000)
            return None, ""
        if step.tool == TOOL_CLICK_BUTTON:
            if clicker is None:
                return "この Server では click_button を使えない", ""
            return clicker.run(step, fonts, names)
        msg, error = call(step.command_id, step.tool, step.arguments)
        if error is not None:
            return error, ""
        assert msg is not None
        if not msg.ok:
            return msg.text or "Agent が失敗を返した", msg.text
        return None, msg.text

    def _call_agent(
        self, agent: AgentGateway, token: str, command_id: str, tool: str, arguments: dict[str, Any]
    ) -> tuple[ResultMessage | None, str | None]:
        """Agent に 1 つ送り、結果を待つ。(結果, None) か (None, 送れない・時間切れの理由)。"""
        event = threading.Event()
        box: list[ResultMessage] = []
        with self._lock:
            self._waiters[command_id] = (event, box, token)
        try:
            try:
                agent.send(command_id, tool, arguments)
            except AgentError as e:
                return None, str(e)
            if not event.wait(self._timeout):
                return None, f"結果が {self._timeout:g} 秒以内に届かなかった"
            return box[0], None
        finally:
            with self._lock:
                self._waiters.pop(command_id, None)
