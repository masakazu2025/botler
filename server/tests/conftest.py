import threading
import time

import pytest

from botler_server.api import create_app
from botler_server.errors import AgentError
from botler_server.mockapp_keymap import MockappKeymapReader
from botler_server.models import AgentMessage, CreateTerminalRequest, ResultMessage, Terminal
from botler_server.repository import InMemoryRunRepository
from botler_server.service import RunService
from botler_server.terminal_repository import SqlTerminalRepository, create_sqlite_engine
from botler_server.terminal_service import TerminalService

TOKEN = "0123456789abcdef-token"
AGENT_URL = "http://agent-a:8750"
TID = "t-1"  # terminal_service が最初に振る ID（conftest の端末）


class _Gateway:
    def __init__(self, fake: "FakeAgent", terminal: Terminal) -> None:
        self._fake = fake
        self._terminal = terminal

    def send(self, command_id: str, tool: str, arguments: dict) -> None:
        self._fake.send(command_id, tool, arguments, self._terminal)


class FakeAgent:
    """送られた命令を覚え、決めた応答（結果・失敗）を返す偽の Agent。"""

    def __init__(self) -> None:
        self.sent: list[tuple[str, str, dict]] = []
        self.sent_to: list[tuple[str, str]] = []  # 送った先の (agent_url, token)
        self.service: RunService | None = None
        self.fail_on: dict[str, str] = {}  # tool -> send 失敗の理由
        self.error_result_tools: set[str] = set()
        self.silent_tools: set[str] = set()
        # screenshot の結果に付ける PNG。撮るたびに前から 1 枚ずつ渡し、最後の 1 枚は繰り返す
        self.screens: list[bytes] = []
        self.shots_taken = 0

    def factory(self, terminal: Terminal) -> _Gateway:
        return _Gateway(self, terminal)

    def send(
        self, command_id: str, tool: str, arguments: dict, terminal: Terminal | None = None
    ) -> None:
        self.sent.append((command_id, tool, arguments))
        self.sent_to.append((terminal.agent_url, terminal.token) if terminal else ("", ""))
        if tool in self.fail_on:
            raise AgentError(self.fail_on[tool])
        if tool in self.silent_tools:
            return
        is_error = tool in self.error_result_tools
        shot = None
        if tool == "screenshot" and self.screens:
            shot = self.screens[min(self.shots_taken, len(self.screens) - 1)]
            self.shots_taken += 1
        if is_error:
            res = ResultMessage(
                command_id,
                tool,
                False,
                {},
                "internal",
                f"{tool} failed",
                text=f"internal: {tool} failed",
            )
        else:
            res = ResultMessage(command_id, tool, True, {}, shot=shot, text="{}")
        msg = AgentMessage("result", "2026-12-17T12:00:00.000+09:00", "dev", res)
        assert self.service is not None
        threading.Thread(
            target=self.service.receive_result, args=(msg, terminal.token if terminal else TOKEN)
        ).start()


def wait_until(cond, timeout=5.0):
    end = time.time() + timeout
    while time.time() < end:
        if cond():
            return True
        time.sleep(0.01)
    return False


@pytest.fixture
def agent():
    return FakeAgent()


@pytest.fixture
def terminals(tmp_path):
    ids = iter(f"t-{i}" for i in range(1, 1000))
    repo = SqlTerminalRepository(create_sqlite_engine(str(tmp_path / "botler.db")))
    svc = TerminalService(repo, id_factory=lambda: next(ids), keymap_reader=MockappKeymapReader())
    svc.create(CreateTerminalRequest("term-a", AGENT_URL, TOKEN))  # TID
    return svc


@pytest.fixture
def make_service(agent, terminals):
    def _make(step_timeout_s=2.0, sleep=lambda s: None, **kwargs):
        service = RunService(
            InMemoryRunRepository(), terminals, agent.factory, step_timeout_s, sleep=sleep, **kwargs
        )
        agent.service = service
        return service

    return _make


@pytest.fixture
def service(make_service):
    return make_service()


@pytest.fixture
def client(service, terminals):
    return create_app(service, terminals).test_client()
