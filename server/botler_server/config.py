"""設定（JSON → dataclass）。欠け・型違いは ConfigError で何が悪いかを返す。"""

import json
from dataclasses import dataclass
from typing import Any


class ConfigError(Exception):
    pass


@dataclass(frozen=True)
class Config:
    host: str
    port: int
    agent_url: str
    token: str
    step_timeout_s: float


def load_config(path: str) -> Config:
    try:
        with open(path, encoding="utf-8") as f:
            data = json.load(f)
    except OSError as e:
        raise ConfigError(f"設定ファイルを読めない: {e}") from e
    except ValueError as e:
        raise ConfigError(f"設定ファイルが JSON でない: {e}") from e
    return parse_config(data)


def _need(data: dict[str, Any], key: str, kind: type | tuple[type, ...], label: str) -> Any:
    if key not in data:
        raise ConfigError(f"設定 {key} がない")
    v = data[key]
    if isinstance(v, bool) or not isinstance(v, kind):
        raise ConfigError(f"設定 {key} は {label} で書く")
    return v


def parse_config(data: Any) -> Config:
    if not isinstance(data, dict):
        raise ConfigError("設定は JSON のオブジェクトで書く")
    listen = _need(data, "listen", str, "host:port の文字列")
    host, sep, port_s = listen.rpartition(":")
    if not sep or not host or not port_s.isdigit() or not 1 <= int(port_s) <= 65535:
        raise ConfigError("設定 listen は host:port（ポートは 1〜65535）で書く")
    agent_url = _need(data, "agent_url", str, "http:// で始まる文字列")
    if not agent_url.startswith("http://") or len(agent_url) <= len("http://"):
        raise ConfigError("設定 agent_url は http:// で始まる URL で書く")
    token = _need(data, "token", str, "文字列")
    if len(token) < 16 or any(c.isspace() for c in token):
        raise ConfigError("設定 token は 16 文字以上で、空白なしで書く")
    timeout = _need(data, "step_timeout_s", (int, float), "数")
    if timeout <= 0:
        raise ConfigError("設定 step_timeout_s は 0 より大きい数で書く")
    return Config(
        host=host,
        port=int(port_s),
        agent_url=agent_url.rstrip("/"),
        token=token,
        step_timeout_s=float(timeout),
    )
