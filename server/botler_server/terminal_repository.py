"""端末の置き場。service は TerminalRepository（Protocol）で使い、置き場所は差し替えられる。

今は sqlite（SQLAlchemy 経由）。SQLAlchemy を使うのはここだけ。
"""

import json
from typing import Protocol

from sqlalchemy import Engine, create_engine, select
from sqlalchemy.exc import IntegrityError
from sqlalchemy.orm import Session, sessionmaker

from .errors import DuplicateNameError
from .models import KeymapEntry, ScreenKeyEntry, Terminal
from .orm import Base, TerminalRow


class TerminalRepository(Protocol):
    def add(self, terminal: Terminal) -> None:
        """name が重なれば DuplicateNameError。"""

    def get(self, terminal_id: str) -> Terminal | None: ...

    def list_all(self) -> list[Terminal]: ...

    def update(self, terminal: Terminal) -> bool:
        """terminal_id の行を置き換える。なければ False。name が重なれば DuplicateNameError。"""

    def delete(self, terminal_id: str) -> bool:
        """消したら True、なければ False。"""


def create_sqlite_engine(db_path: str) -> Engine:
    return create_engine(f"sqlite:///{db_path}")


def _to_terminal(row: TerminalRow) -> Terminal:
    data = json.loads(row.keymap_json)
    keymap = tuple(KeymapEntry(d["name"], d["key"], d["conflict"]) for d in data["keymap"])
    screen_keymap = tuple(
        ScreenKeyEntry(d["screen"], d["name"], d["key"]) for d in data["screen_keymap"]
    )
    return Terminal(
        row.terminal_id,
        row.name,
        row.agent_url,
        row.token,
        row.app_settings_dir,
        keymap,
        row.keymap_error,
        screen_keymap,
    )


def _keymap_json(terminal: Terminal) -> str:
    return json.dumps(
        {
            "keymap": [
                {"name": e.name, "key": e.key, "conflict": e.conflict} for e in terminal.keymap
            ],
            "screen_keymap": [
                {"screen": e.screen, "name": e.name, "key": e.key} for e in terminal.screen_keymap
            ],
        },
        ensure_ascii=False,
    )


class SqlTerminalRepository:
    def __init__(self, engine: Engine) -> None:
        self._sessions = sessionmaker(engine, expire_on_commit=False)
        Base.metadata.create_all(engine)

    def _commit(self, session: Session) -> None:
        try:
            session.commit()
        except IntegrityError as e:
            session.rollback()
            raise DuplicateNameError(str(e.orig)) from e

    def add(self, terminal: Terminal) -> None:
        with self._sessions() as s:
            s.add(
                TerminalRow(
                    terminal_id=terminal.terminal_id,
                    name=terminal.name,
                    agent_url=terminal.agent_url,
                    token=terminal.token,
                    app_settings_dir=terminal.app_settings_dir,
                    keymap_json=_keymap_json(terminal),
                    keymap_error=terminal.keymap_error,
                )
            )
            self._commit(s)

    def get(self, terminal_id: str) -> Terminal | None:
        with self._sessions() as s:
            row = s.get(TerminalRow, terminal_id)
            return _to_terminal(row) if row else None

    def list_all(self) -> list[Terminal]:
        with self._sessions() as s:
            rows = s.scalars(select(TerminalRow).order_by(TerminalRow.name)).all()
            return [_to_terminal(r) for r in rows]

    def update(self, terminal: Terminal) -> bool:
        with self._sessions() as s:
            row = s.get(TerminalRow, terminal.terminal_id)
            if row is None:
                return False
            row.name = terminal.name
            row.agent_url = terminal.agent_url
            row.token = terminal.token
            row.app_settings_dir = terminal.app_settings_dir
            row.keymap_json = _keymap_json(terminal)
            row.keymap_error = terminal.keymap_error
            self._commit(s)
            return True

    def delete(self, terminal_id: str) -> bool:
        with self._sessions() as s:
            row = s.get(TerminalRow, terminal_id)
            if row is None:
                return False
            s.delete(row)
            self._commit(s)
            return True
