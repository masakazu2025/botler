"""端末の登録・一覧・取得・更新・削除。flask を import しない。"""

import uuid
from collections.abc import Callable

from .errors import ConflictError, DuplicateNameError, NotFoundError
from .models import (
    CreateTerminalRequest,
    Terminal,
    TerminalListResponse,
    TerminalView,
    UpdateTerminalRequest,
)
from .terminal_repository import TerminalRepository


def new_terminal_id() -> str:
    return "t-" + uuid.uuid4().hex[:12]


def to_view(t: Terminal) -> TerminalView:
    return TerminalView(t.terminal_id, t.name, t.agent_url)


class TerminalService:
    def __init__(
        self,
        repository: TerminalRepository,
        id_factory: Callable[[], str] = new_terminal_id,
    ) -> None:
        self._repo = repository
        self._id_factory = id_factory

    def create(self, req: CreateTerminalRequest) -> TerminalView:
        t = Terminal(self._id_factory(), req.name, req.agent_url, req.token)
        try:
            self._repo.add(t)
        except DuplicateNameError as e:
            raise ConflictError(f"name {req.name!r} の端末がもうある") from e
        return to_view(t)

    def list_all(self) -> TerminalListResponse:
        return TerminalListResponse([to_view(t) for t in self._repo.list_all()])

    def get(self, terminal_id: str) -> TerminalView:
        return to_view(self.get_terminal(terminal_id))

    def get_terminal(self, terminal_id: str) -> Terminal:
        """token を含む端末。service の中（run）で使う。"""
        t = self._repo.get(terminal_id)
        if t is None:
            raise NotFoundError(f"terminal {terminal_id} は見つからない")
        return t

    def update(self, terminal_id: str, req: UpdateTerminalRequest) -> TerminalView:
        cur = self.get_terminal(terminal_id)
        new = Terminal(
            terminal_id,
            cur.name if req.name is None else req.name,
            cur.agent_url if req.agent_url is None else req.agent_url,
            cur.token if req.token is None else req.token,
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

    def tokens(self) -> list[str]:
        return [t.token for t in self._repo.list_all()]
