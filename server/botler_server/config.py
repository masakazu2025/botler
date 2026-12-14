"""設定（JSON → dataclass）。欠け・型違いは ConfigError で何が悪いかを返す。"""

import json
from dataclasses import dataclass, field
from typing import Any


class ConfigError(Exception):
    pass


DEFAULT_FONTS = (
    "Yu Gothic UI",
    "Meiryo UI",
    "Meiryo",
    "Yu Gothic",
    "BIZ UDGothic",
    "MS UI Gothic",
    "MS Gothic",
)


@dataclass(frozen=True)
class ClickButtonConfig:
    """STEP click_button の設定。設定ファイルの "click_button" の節（なければ全部既定）。"""

    fonts: tuple[str, ...] = DEFAULT_FONTS  # フォントを決めるときの候補
    size_min: int = 9  # 大きさの候補（物理ピクセル）
    size_max: int = 24
    threshold: float = 0.62  # この点以上を「見つかった」とする（0〜1）
    decide_max_words: int = (
        5  # フォントを決めるとき、照らす言葉の数の上限（run の click_button の名前）
    )
    retry_interval_ms: int = 200  # 見つからないとき、次に撮るまでの間
    timeout_ms: int = 10000  # STEP が timeout_ms を持たないときの、見つかるまで待つ上限


@dataclass(frozen=True)
class Config:
    host: str
    port: int
    db_path: str
    step_timeout_s: float
    click_button: ClickButtonConfig = field(default_factory=ClickButtonConfig)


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


def _parse_click_button(data: Any) -> ClickButtonConfig:
    if not isinstance(data, dict):
        raise ConfigError("設定 click_button は JSON のオブジェクトで書く")
    d = ClickButtonConfig()
    fonts = data.get("fonts", list(d.fonts))
    if not isinstance(fonts, list) or not fonts or not all(isinstance(f, str) and f for f in fonts):
        raise ConfigError("設定 click_button.fonts は空でない文字列の配列で書く")

    def num(key: str, default: Any, kind: type | tuple[type, ...], label: str) -> Any:
        v = data.get(key, default)
        if isinstance(v, bool) or not isinstance(v, kind):
            raise ConfigError(f"設定 click_button.{key} は {label} で書く")
        return v

    size_min = num("size_min", d.size_min, int, "整数")
    size_max = num("size_max", d.size_max, int, "整数")
    if not 1 <= size_min <= size_max <= 200:
        raise ConfigError(
            "設定 click_button の size_min・size_max は 1 <= size_min <= size_max <= 200"
        )
    threshold = num("threshold", d.threshold, (int, float), "数")
    if not 0 < threshold <= 1:
        raise ConfigError("設定 click_button.threshold は 0 より大きく 1 以下の数で書く")
    words = num("decide_max_words", d.decide_max_words, int, "整数")
    if not 1 <= words <= 20:
        raise ConfigError("設定 click_button.decide_max_words は 1〜20 の整数で書く")
    retry = num("retry_interval_ms", d.retry_interval_ms, int, "整数")
    if not 0 <= retry <= 60000:
        raise ConfigError("設定 click_button.retry_interval_ms は 0〜60000 の整数で書く")
    timeout = num("timeout_ms", d.timeout_ms, int, "整数")
    if not 0 <= timeout <= 600000:
        raise ConfigError("設定 click_button.timeout_ms は 0〜600000 の整数で書く")
    return ClickButtonConfig(
        tuple(fonts), size_min, size_max, float(threshold), words, retry, timeout
    )


def parse_config(data: Any) -> Config:
    if not isinstance(data, dict):
        raise ConfigError("設定は JSON のオブジェクトで書く")
    listen = _need(data, "listen", str, "host:port の文字列")
    host, sep, port_s = listen.rpartition(":")
    if not sep or not host or not port_s.isdigit() or not 1 <= int(port_s) <= 65535:
        raise ConfigError("設定 listen は host:port（ポートは 1〜65535）で書く")
    db_path = _need(data, "db_path", str, "sqlite のファイルのパスの文字列")
    if not db_path.strip():
        raise ConfigError("設定 db_path は空でないパスで書く")
    timeout = _need(data, "step_timeout_s", (int, float), "数")
    if timeout <= 0:
        raise ConfigError("設定 step_timeout_s は 0 より大きい数で書く")
    return Config(
        host=host,
        port=int(port_s),
        db_path=db_path,
        step_timeout_s=float(timeout),
        click_button=_parse_click_button(data["click_button"])
        if "click_button" in data
        else ClickButtonConfig(),
    )
