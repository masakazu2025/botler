"""STEP click_button：画面を撮ってボタン名を見つけ、真ん中を押す。flask を import しない。

見つける処理は button_finder にあり、ここは Agent の今ある screenshot と click をつなぐだけ。
"""

import time
from collections.abc import Callable, Sequence
from typing import Any

import numpy as np

from .button_finder import ButtonFinder, Font, Match, decode_png
from .config import ClickButtonConfig
from .models import ResultMessage, StepRecord

# (command_id, tool, arguments) → (結果, 送れなかった・時間切れの理由)。どちらか一方だけが入る
CallAgent = Callable[[str, str, dict[str, Any]], tuple[ResultMessage | None, str | None]]
# run の間だけ覚えるフォント。キーは STEP が指定した（family, size）
FontMemo = dict[tuple[str | None, int | None], Font]


def _crop(gray: np.ndarray, region: dict[str, int] | None) -> tuple[np.ndarray, int, int] | None:
    """region（メインの画面の左上が原点）の所を切り出す。絵の外なら None。"""
    if region is None:
        return gray, 0, 0
    h, w = gray.shape
    x0, y0 = region["x"], region["y"]
    x1, y1 = min(w, x0 + region["width"]), min(h, y0 + region["height"])
    if x0 >= x1 or y0 >= y1:
        return None
    return gray[y0:y1, x0:x1], x0, y0


class ButtonClicker:
    def __init__(
        self,
        call: CallAgent,
        finder: ButtonFinder,
        config: ClickButtonConfig,
        sleep: Callable[[float], None] = time.sleep,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self._call = call
        self._finder = finder
        self._cfg = config
        self._sleep = sleep
        self._clock = clock

    def run(
        self, step: StepRecord, memo: FontMemo, names: Sequence[str] = ()
    ) -> tuple[str | None, str]:
        """(error, text)。error が None なら成功。names は run の click_button の名前の全部。"""
        args = step.arguments
        name: str = args["name"]
        region = args.get("region")
        font_arg = args.get("font") or {}
        family: str | None = font_arg.get("family")
        size: int | None = font_arg.get("size")
        timeout_s = args.get("timeout_ms", self._cfg.timeout_ms) / 1000
        key = (family, size)
        # フォントを決める言葉：今探す名前を先頭に、ほかの STEP の名前も足す（多数決で外しにくく）
        words = [name, *[n for n in names if n != name]][: self._cfg.decide_max_words]
        start = self._clock()
        shots = 0
        decide_ms: float | None = None
        best: tuple[Match, int, int] | None = None  # 最高点とその位置（画面の座標）

        while True:
            shots += 1
            res, err = self._call(f"{step.command_id}-s{shots}", "screenshot", {})
            if err is not None:
                return err, ""
            assert res is not None
            if res.is_error:
                return res.text or "screenshot が失敗した", res.text
            if res.shot is None:
                return "screenshot の結果に画像がない", res.text
            gray = decode_png(res.shot)
            if gray is None:
                return "screenshot の画像を読めない", res.text
            cropped = _crop(gray, region)
            if cropped is None:
                return "region が撮った画面の外にある", f"screen: {gray.shape[1]}x{gray.shape[0]}"
            image, ox, oy = cropped

            font = memo.get(key)
            if font is None and family is not None and size is not None:
                font = Font(family, size)
            match: Match | None
            if font is None:
                t0 = self._clock()
                decision = self._finder.decide_font(image, words, family, size)
                decide_ms = (self._clock() - t0) * 1000
                match = decision.match
                if decision.font is not None:
                    font = memo[key] = decision.font
            else:
                match = self._finder.find(image, name, font)

            if match is not None:
                if best is None or match.score > best[0].score:
                    best = (match, ox + match.x, oy + match.y)
                if match.found:
                    return self._click(step, match, ox, oy, font, shots, start, decide_ms)

            elapsed = self._clock() - start
            if elapsed >= timeout_s:
                return self._timed_out(name, best, font, shots, elapsed, decide_ms)
            self._sleep(min(self._cfg.retry_interval_ms / 1000, timeout_s - elapsed))

    def _click(
        self,
        step: StepRecord,
        match: Match,
        ox: int,
        oy: int,
        font: Font | None,
        shots: int,
        start: float,
        decide_ms: float | None,
    ) -> tuple[str | None, str]:
        found_ms = (self._clock() - start) * 1000
        x, y = ox + match.x, oy + match.y
        res, err = self._call(f"{step.command_id}-c", "click", {"x": x, "y": y})
        text = (
            f"clicked ({x}, {y})\nscore: {match.score:.3f}\nshots: {shots}\n"
            f"found_ms: {found_ms:.0f}\n{self._font_lines(font, decide_ms)}"
        )
        if err is not None:
            return err, text
        assert res is not None
        if res.is_error:
            return res.text or "click が失敗した", text
        return None, text

    def _timed_out(
        self,
        name: str,
        best: tuple[Match, int, int] | None,
        font: Font | None,
        shots: int,
        elapsed: float,
        decide_ms: float | None,
    ) -> tuple[str | None, str]:
        if best is None:
            top = "最高点: なし（ひな形を描けないか、探す範囲より大きい）"
            hint = ""
        else:
            top = f"最高点: {best[0].score:.3f} 位置 ({best[1]}, {best[2]})"
            hint = f"（{top}）"
        text = (
            f"not found\n{top}\nshots: {shots}\nelapsed_ms: {elapsed * 1000:.0f}\n"
            f"{self._font_lines(font, decide_ms)}"
        )
        return f"ボタン「{name}」が {elapsed:.1f} 秒以内に見つからなかった{hint}", text

    @staticmethod
    def _font_lines(font: Font | None, decide_ms: float | None) -> str:
        if font is None:
            line = "font: 決められなかった\n"
        else:
            line = f"font: {font.family} {font.size}px\n"
        if decide_ms is not None:
            line += f"font_decide_ms: {decide_ms:.0f}\n"
        return line
