"""設定を読み、Flask の開発用サーバーで起動する。"""

import logging
import sys

from .agent_client import HttpAgentClient
from .api import create_app
from .config import ConfigError, load_config
from .repository import InMemoryRunRepository
from .service import RunService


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
    service = RunService(
        InMemoryRunRepository(),
        HttpAgentClient(cfg.agent_url, cfg.token),
        cfg.step_timeout_s,
    )
    app = create_app(service, cfg.token)
    app.run(host=cfg.host, port=cfg.port, threaded=True, use_reloader=False)
    return 0
