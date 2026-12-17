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
    terminal_id: str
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
    terminal_id: str
    steps: list[StepView] = field(default_factory=list)


@dataclass(frozen=True)
class ResultMessage:
    """/results の type: result の body（tool の実行結果）。"""

    id: str
    tool: str
    ok: bool
    data: dict[str, Any] = field(default_factory=dict)  # ok のときの戻り値
    error_code: str | None = None  # ok でないときのエラーコード
    error_message: str | None = None
    error_data: dict[str, Any] | None = None
    shot: bytes | None = None  # screenshot の data.png をデコードした PNG
    text: str = ""  # STEP の記録に残す文字列（成功なら data の JSON、失敗なら "<code>: <message>"）


@dataclass(frozen=True)
class AgentMessage:
    """/results に届くエンベロープ。type が started のとき result はない。"""

    type: str  # "result" | "started"
    sent_at: str
    agent_version: str
    result: ResultMessage | None = None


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
    terminal_id: str
    steps: list[StepRecord]


# 端末（業務アプリが動き、Agent が入っている機械）
@dataclass(frozen=True)
class KeymapEntry:
    """キー名（ボタン名）と、押すキー（Agent の press_key が受ける VK 文字列）。

    conflict が真のときは、画面をまたいで違うキーが割り当てられた名前で、key は持たない。
    """

    name: str
    key: str | None
    conflict: bool = False


@dataclass(frozen=True)
class ScreenKeyEntry:
    """画面ごとの割り当て。screen の画面で、name のキーを押すときの VK 文字列。"""

    screen: str
    name: str
    key: str


@dataclass(frozen=True)
class KeymapData:
    """KeymapReader が返す、名前ごとのキーマップと、画面ごとの割り当て。"""

    keymap: list[KeymapEntry]
    screen_keymap: list[ScreenKeyEntry]


@dataclass(frozen=True)
class Terminal:
    """service・repository が持つ端末。token を含むので、そのまま api の外へ返さない。"""

    terminal_id: str
    name: str
    agent_url: str
    token: str
    app_settings_dir: str = ""
    keymap: tuple[KeymapEntry, ...] = ()
    keymap_error: str | None = None
    screen_keymap: tuple[ScreenKeyEntry, ...] = ()


@dataclass(frozen=True)
class CreateTerminalRequest:
    name: str
    agent_url: str
    token: str
    app_settings_dir: str = ""


@dataclass(frozen=True)
class UpdateTerminalRequest:
    """渡した項目だけ変える（None は変えない）。"""

    name: str | None = None
    agent_url: str | None = None
    token: str | None = None
    app_settings_dir: str | None = None


@dataclass(frozen=True)
class TerminalView:
    """返す端末。token は返さない。"""

    terminal_id: str
    name: str
    agent_url: str
    app_settings_dir: str


@dataclass(frozen=True)
class KeymapEntryView:
    name: str
    key: str | None
    conflict: bool


@dataclass(frozen=True)
class ScreenKeyEntryView:
    screen: str
    name: str
    key: str


@dataclass(frozen=True)
class TerminalDetailView:
    """取得（1 台）で返す端末。キーマップを含む。token は返さない。"""

    terminal_id: str
    name: str
    agent_url: str
    app_settings_dir: str
    keymap: list[KeymapEntryView]
    keymap_error: str | None
    screen_keymap: list[ScreenKeyEntryView]


@dataclass(frozen=True)
class TerminalListResponse:
    terminals: list[TerminalView]
