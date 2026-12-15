"""設定を読み、Flask の開発用サーバーで起動する。"""

import logging
import sys

from .agent_client import HttpAgentClient
from .api import create_app
from .button_finder import ButtonFinder
from .config import ConfigError, load_config
from .gdi_text import gdi_render
from .mockapp_keymap import MockappKeymapReader
from .repository import InMemoryRunRepository
from .service import RunService
from .terminal_repository import SqlTerminalRepository, create_sqlite_engine
from .terminal_service import TerminalService


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("使い方: python -m botler_server <設定ファイル.json>", file=sys.stderr)
        return 2
    try:
        cfg = load_config(argv[1])
    except ConfigError as e:
        print(f"botler server: 設定が悪い: {e}", file=sys.stderr)
        return 2
    logging.basicConfig(level=logging.INFO, format="botler server: %(message)s")
    cb = cfg.click_button
    terminals = TerminalService(
        SqlTerminalRepository(create_sqlite_engine(cfg.db_path)),
        keymap_reader=MockappKeymapReader(),
    )
    service = RunService(
        InMemoryRunRepository(),
        terminals,
        lambda t: HttpAgentClient(t.agent_url, t.token),
        cfg.step_timeout_s,
        finder=ButtonFinder(
            gdi_render,
            cb.fonts,
            range(cb.size_min, cb.size_max + 1),
            cb.threshold,
        ),
        click_button=cb,
    )
    app = create_app(service, terminals)
    app.run(host=cfg.host, port=cfg.port, threaded=True, use_reloader=False)
    return 0
