"""DB の表（SQLAlchemy のモデル）。dataclass とは混ぜない。repository だけが使う。"""

from sqlalchemy import String
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column


class Base(DeclarativeBase):
    pass


class TerminalRow(Base):
    __tablename__ = "terminals"

    terminal_id: Mapped[str] = mapped_column(String, primary_key=True)
    name: Mapped[str] = mapped_column(String, unique=True, nullable=False)
    agent_url: Mapped[str] = mapped_column(String, nullable=False)
    token: Mapped[str] = mapped_column(String, nullable=False)
    app_settings_dir: Mapped[str] = mapped_column(String, nullable=False, default="")
    keymap_json: Mapped[str] = mapped_column(String, nullable=False, default="[]")
    keymap_error: Mapped[str | None] = mapped_column(String, nullable=True)
