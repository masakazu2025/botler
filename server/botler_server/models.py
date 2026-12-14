"""service と api のあいだで受け渡す dataclass。"""

from dataclasses import dataclass, field
from typing import Any

TOOLS_TO_AGENT = ("click", "press_key", "focus_window")
TOOL_WAIT = "wait"
TOOL_CLICK_BUTTON = "click_button"
ALL_TOOLS = (*TOOLS_TO_AGENT, TOOL_WAIT, TOOL_CLICK_BUTTON)
MAX_STEPS = 100
MAX_WAIT_MS = 60000
MAX_TIMEOUT_MS = 600000
MAX_FONT_SIZE = 200


@dataclass(frozen=True)
class StepSpec:
    tool: str
    arguments: dict[str, Any]


@dataclass(frozen=True)
class CreateRunRequest:
    steps: list[StepSpec]


@dataclass(frozen=True)
class CreateRunResponse:
    run_id: str


@dataclass(frozen=True)
class StepView:
    index: int
    tool: str
    arguments: dict[str, Any]
    state: str
    text: str
    error: str | None


@dataclass(frozen=True)
class RunView:
    run_id: str
    state: str
    steps: list[StepView] = field(default_factory=list)


@dataclass(frozen=True)
class ResultMessage:
    """Agent が /results に送る result パートの中身。"""

    id: str
    tool: str
    is_error: bool
    text: str
    shot: bytes | None = None  # 結果に付いた最初の画像（PNG）


# repository が持つ可変の記録
@dataclass
class StepRecord:
    index: int
    command_id: str
    tool: str
    arguments: dict[str, Any]
    state: str = "pending"
    text: str = ""
    error: str | None = None


@dataclass
class RunRecord:
    run_id: str
    state: str
    steps: list[StepRecord]
