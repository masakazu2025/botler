"""キーマップ（キー名 → VK 文字列）。設定の読み取りは差し替えられる。flask を import しない。"""

from typing import Protocol

from .models import KeymapData, KeymapEntry


class KeymapReader(Protocol):
    def read(self, app_settings_dir: str) -> KeymapData:
        """アプリの設定フォルダーから、キー名と VK 文字列の対応を読む。

        読めなければ KeymapReadError。
        名前ごとのキーマップは、重なり（同じ名前に違うキー）の印までつけて返す。
        画面ごとの割り当ては、画面の順・画面の中は行の順で返す。
        """


def to_vk(key: str) -> str:
    """`F2` → `VK_F2`、`Shift+F5` → `VK_SHIFT+VK_F5`（Agent の press_key が受ける形）。"""
    return "+".join(f"VK_{part.upper()}" for part in key.split("+"))


def build_keymap(pairs: list[tuple[str, str]]) -> list[KeymapEntry]:
    """(ボタン名, `F2` 形式のキー) の並びから、名前ごとのキーマップを作る。

    同じ名前に違うキーがあれば重なり（conflict）で、key は持たない。同じキーなら重なりではない。
    """
    keys: dict[str, set[str]] = {}
    for name, key in pairs:
        keys.setdefault(name, set()).add(key)
    out: list[KeymapEntry] = []
    for name, ks in keys.items():
        if len(ks) == 1:
            out.append(KeymapEntry(name, to_vk(next(iter(ks))), False))
        else:
            out.append(KeymapEntry(name, None, True))
    return out
