"""端末の登録・一覧・取得・更新・削除。flask を import しない。"""

import hmac
import uuid
from collections.abc import Callable

from .errors import ConflictError, DuplicateNameError, KeymapReadError, NotFoundError
from .keymap import KeymapReader
from .models import (
    CreateTerminalRequest,
    KeymapData,
    KeymapEntryView,
    ScreenKeyEntryView,
    Terminal,
    TerminalDetailView,
    TerminalListResponse,
    TerminalView,
    UpdateTerminalRequest,
)
from .terminal_repository import TerminalRepository


def new_terminal_id() -> str:
    return "t-" + uuid.uuid4().hex[:12]


def to_view(t: Terminal) -> TerminalView:
    return TerminalView(t.terminal_id, t.name, t.agent_url, t.app_settings_dir)


def to_detail_view(t: Terminal) -> TerminalDetailView:
    return TerminalDetailView(
        t.terminal_id,
        t.name,
        t.agent_url,
        t.app_settings_dir,
        [KeymapEntryView(e.name, e.key, e.conflict) for e in t.keymap],
        t.keymap_error,
        [ScreenKeyEntryView(e.screen, e.name, e.key) for e in t.screen_keymap],
    )


class TerminalService:
    def __init__(
        self,
        repository: TerminalRepository,
        id_factory: Callable[[], str] = new_terminal_id,
        keymap_reader: KeymapReader | None = None,
    ) -> None:
        self._repo = repository
        self._id_factory = id_factory
        self._keymap_reader = keymap_reader

    def _read_keymap(self, app_settings_dir: str) -> tuple[KeymapData, str | None]:
        """(キーマップ, 読めなかった理由)。登録・更新のときだけ作る。読めなくても失敗にしない。"""
        if not app_settings_dir or self._keymap_reader is None:
            return KeymapData([], []), None
        try:
            return self._keymap_reader.read(app_settings_dir), None
        except KeymapReadError as e:
            return KeymapData([], []), str(e)

    def create(self, req: CreateTerminalRequest) -> TerminalView:
        keymap, error = self._read_keymap(req.app_settings_dir)
        t = Terminal(
            self._id_factory(),
            req.name,
            req.agent_url,
            req.token,
            req.app_settings_dir,
            tuple(keymap.keymap),
            error,
            tuple(keymap.screen_keymap),
        )
        try:
            self._repo.add(t)
        except DuplicateNameError as e:
            raise ConflictError(f"name {req.name!r} の端末がもうある") from e
        return to_view(t)

    def list_all(self) -> TerminalListResponse:
        return TerminalListResponse([to_view(t) for t in self._repo.list_all()])

    def get(self, terminal_id: str) -> TerminalDetailView:
        return to_detail_view(self.get_terminal(terminal_id))

    def get_terminal(self, terminal_id: str) -> Terminal:
        """token を含む端末。service の中（run）で使う。"""
        t = self._repo.get(terminal_id)
        if t is None:
            raise NotFoundError(f"terminal {terminal_id} は見つからない")
        return t

    def update(self, terminal_id: str, req: UpdateTerminalRequest) -> TerminalView:
        cur = self.get_terminal(terminal_id)
        # 更新のたびにキーマップを作り直す（設定ファイルを直したあとに取り込める）
        app_settings_dir = (
            cur.app_settings_dir if req.app_settings_dir is None else req.app_settings_dir
        )
        keymap, error = self._read_keymap(app_settings_dir)
        new = Terminal(
            terminal_id,
            cur.name if req.name is None else req.name,
            cur.agent_url if req.agent_url is None else req.agent_url,
            cur.token if req.token is None else req.token,
            app_settings_dir,
            tuple(keymap.keymap),
            error,
            tuple(keymap.screen_keymap),
        )
        try:
            found = self._repo.update(new)
        except DuplicateNameError as e:
            raise ConflictError(f"name {new.name!r} の端末がもうある") from e
        if not found:
            raise NotFoundError(f"terminal {terminal_id} は見つからない")
        return to_view(new)

    def delete(self, terminal_id: str) -> None:
        if not self._repo.delete(terminal_id):
            raise NotFoundError(f"terminal {terminal_id} は見つからない")

    def find_by_token(self, token: str) -> Terminal | None:
        """token が当たる端末。なければ None。"""
        for t in self._repo.list_all():
            if hmac.compare_digest(token.encode(), t.token.encode()):
                return t
        return None

    def tokens(self) -> list[str]:
        return [t.token for t in self._repo.list_all()]
