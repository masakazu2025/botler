"""mockapp 用のキーマップの読み取り。`<app_settings_dir>/footer.csv` を読む。

形式は mockapp/README.md の「footer.csv（フッターのボタン）」。
"""

import csv
import re
from pathlib import Path

from .errors import KeymapReadError
from .keymap import build_keymap, to_vk
from .models import KeymapData, ScreenKeyEntry

HEADER = ["screen", "row", "slot", "button", "key"]
SCREEN_BUTTONS: dict[str, tuple[str, ...]] = {
    "list": ("新規", "編集", "削除", "検索", "設定"),
    "new": ("登録", "取消"),
    "edit": ("更新", "削除", "取消"),
    "settings": ("戻る",),
}
# (row, slot, button, key)
Row = tuple[int, int, str, str]
DEFAULT_ROWS: dict[str, list[Row]] = {
    "list": [
        (1, 1, "新規", "F1"),
        (1, 2, "編集", "F2"),
        (1, 3, "削除", "F3"),
        (2, 1, "検索", "Shift+F5"),
        (2, 12, "設定", "Shift+F12"),
    ],
    "new": [(1, 1, "登録", "F9"), (1, 2, "取消", "F2")],
    "edit": [(1, 1, "更新", "F1"), (1, 8, "取消", "F8"), (2, 5, "削除", "F4")],
    "settings": [(1, 12, "戻る", "F12")],
}
_KEY_RE = re.compile(r"(Shift\+)?F([1-9]|1[0-2])")
_INT_RE = re.compile(r"[0-9]+")


def _parse_row(cols: list[str]) -> tuple[str, Row] | None:
    """1 行を確かめる。不正なら None。重なりは見ない。"""
    if len(cols) != len(HEADER):
        return None
    screen, row_s, slot_s, button, key = (c.strip() for c in cols)
    if screen not in SCREEN_BUTTONS or button not in SCREEN_BUTTONS[screen]:
        return None
    if not _INT_RE.fullmatch(row_s) or not _INT_RE.fullmatch(slot_s):
        return None
    row, slot = int(row_s), int(slot_s)
    if row not in (1, 2) or not 1 <= slot <= 12:
        return None
    if not _KEY_RE.fullmatch(key):
        return None
    return screen, (row, slot, button, key)


def parse_footer(text: str) -> dict[str, list[Row]]:
    """footer.csv の中身から、画面ごとの有効な行を返す。"""
    lines = list(csv.reader(text.splitlines()))
    if not lines or [c.strip() for c in lines[0]] != HEADER:
        return {s: list(r) for s, r in DEFAULT_ROWS.items()}
    per: dict[str, list[Row]] = {s: [] for s in SCREEN_BUTTONS}
    for cols in lines[1:]:
        parsed = _parse_row(cols)
        if parsed is None:
            continue
        screen, row = parsed
        kept = per[screen]
        if any((k[0], k[1]) == (row[0], row[1]) or k[2] == row[2] or k[3] == row[3] for k in kept):
            continue  # 画面の中での重なりは、先に書いた行を残す
        kept.append(row)
    return {s: (rows or list(DEFAULT_ROWS[s])) for s, rows in per.items()}


class MockappKeymapReader:
    def read(self, app_settings_dir: str) -> KeymapData:
        base = Path(app_settings_dir)
        try:
            if not base.is_dir():
                raise KeymapReadError(f"フォルダー {app_settings_dir} がない")
            path = base / "footer.csv"
            if path.is_file():
                text = path.read_text(encoding="utf-8-sig")
            else:
                text = ""  # なければ既定の内容（mockapp は無ければ既定で作る）
        except OSError as e:
            raise KeymapReadError(f"{app_settings_dir} を読めない: {e}") from e
        except UnicodeDecodeError as e:
            raise KeymapReadError(f"footer.csv が UTF-8 でない: {e}") from e
        per = parse_footer(text)
        pairs = [(row[2], row[3]) for rows in per.values() for row in rows]
        screen_keymap = [
            ScreenKeyEntry(screen, row[2], to_vk(row[3]))
            for screen, rows in per.items()
            for row in rows
        ]
        return KeymapData(build_keymap(pairs), screen_keymap)
