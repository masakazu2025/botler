"""画面の絵から、ボタン名の文字を見つける。click を知らない独立したモジュール。

flask も service も import しない。
やり方：ボタン名の文字をフォントと大きさを決めて描き（ひな形）、画面に照らして（正規化相互相関）、
いちばん点の高い所を見つかった位置とする。
フォントと大きさは、最初に候補を総当たりして 1 通りに決める。
暗い配色は、白地に黒のひな形に合わせて白黒を反す。
"""

import os
from collections import Counter
from collections.abc import Callable, Sequence
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass

import cv2
import numpy as np

# （文字, フォント名, 大きさ）→ 白地に黒のグレーのひな形。描けないときは None
TextRenderer = Callable[[str, str, int], np.ndarray | None]


@dataclass(frozen=True)
class Font:
    family: str
    size: int


@dataclass(frozen=True)
class Match:
    """照らした結果。x・y は見つかった文字の真ん中（渡した絵の左上が原点）。"""

    score: float
    x: int
    y: int
    found: bool


@dataclass(frozen=True)
class Decision:
    """フォントを決めた結果。決められなかったときは font が None で、match は最高点。"""

    font: Font | None
    match: Match | None


def decode_png(data: bytes) -> np.ndarray | None:
    """PNG（などの画像のバイト列）をグレーの配列にする。読めなければ None。"""
    img = cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_GRAYSCALE)
    return img


def _is_light(gray: np.ndarray) -> bool:
    return float(gray.mean()) > 128


def _best(gray: np.ndarray, tmpl: np.ndarray) -> tuple[float, int, int] | None:
    """gray の中で tmpl にいちばん合う点と、その真ん中の位置。入らなければ None。"""
    th, tw = tmpl.shape
    if th > gray.shape[0] or tw > gray.shape[1]:
        return None
    res = cv2.matchTemplate(gray, tmpl, cv2.TM_CCOEFF_NORMED)
    res = np.nan_to_num(res, nan=-1.0, posinf=-1.0, neginf=-1.0)
    iy, ix = np.unravel_index(int(res.argmax()), res.shape)
    score = max(-1.0, min(1.0, float(res[iy, ix])))
    return score, int(ix) + tw // 2, int(iy) + th // 2


class ButtonFinder:
    def __init__(
        self,
        render: TextRenderer,
        families: Sequence[str],
        sizes: Sequence[int],
        threshold: float,
    ) -> None:
        self._render = render
        self._families = tuple(families)
        self._sizes = tuple(sizes)
        self._threshold = threshold
        self._cache: dict[tuple[str, str, int], np.ndarray | None] = {}
        # OpenCV は照合のあいだ GIL を手放すので、候補を並べて照らして速くする
        self._pool = ThreadPoolExecutor(max_workers=min(8, os.cpu_count() or 1))

    def _template(self, name: str, font: Font) -> np.ndarray | None:
        key = (name, font.family, font.size)
        if key not in self._cache:
            t = self._render(name, font.family, font.size)
            # 平らなひな形は照らせない
            self._cache[key] = t if t is not None and float(t.std()) > 0 else None
        return self._cache[key]

    def _search(self, light: np.ndarray, dark: np.ndarray, tmpl: np.ndarray, first_light: bool):
        """まず配色に合う向きで照らし、閾値に届かなければ白黒を反した向きでも照らして、高い方を返す。"""
        first, second = (light, dark) if first_light else (dark, light)
        a = _best(first, tmpl)
        if a is not None and a[0] >= self._threshold:
            return a
        b = _best(second, tmpl)
        return max((r for r in (a, b) if r is not None), default=None, key=lambda r: r[0])

    def candidates(self, family: str | None = None, size: int | None = None) -> list[Font]:
        families = [family] if family else list(self._families)
        sizes = [size] if size else list(self._sizes)
        return [Font(f, s) for f in families for s in sizes]

    def _scan(
        self, image: np.ndarray, name: str, fonts: Sequence[Font]
    ) -> tuple[float, Font, int, int] | None:
        """fonts の全部で image に照らし、点がいちばん高いもの（点, フォント, x, y）を返す。"""

        def one(font: Font):
            tmpl = self._template(name, font)
            r = _best(image, tmpl) if tmpl is not None else None
            return None if r is None else (r[0], font, r[1], r[2])

        results = [r for r in self._pool.map(one, fonts) if r is not None]
        return max(results, key=lambda r: r[0], default=None)

    def decide_font(
        self,
        gray: np.ndarray,
        names: Sequence[str],
        family: str | None = None,
        size: int | None = None,
    ) -> Decision:
        """names（先頭が今探す名前）の文字で、候補を総当たりして 1 通りに決める。

        名前ごとに点がいちばん高い（フォント, 大きさ）に 1 票入れ（閾値に届いたものだけ）、
        票が多いものに決める（同数は点の合計が高い方）。2 票が揃ったらそこでやめる。
        family・size が決まっていれば、その分は探さない。
        match は、決めたフォントでの names[0] の照合。
        """
        fonts = self.candidates(family, size)
        inverted = 255 - gray
        first, second = (gray, inverted) if _is_light(gray) else (inverted, gray)
        votes: Counter[Font] = Counter()
        total: dict[Font, float] = {}
        fallback: Match | None = None
        for i, name in enumerate(names):
            # 配色に合う向きを照らし、閾値に届かなかったときだけ反した向きも照らす
            top = self._scan(first, name, fonts)
            if top is None or top[0] < self._threshold:
                other = self._scan(second, name, fonts)
                if other is not None and (top is None or other[0] > top[0]):
                    top = other
            if top is None:
                continue
            if i == 0:
                fallback = Match(top[0], top[2], top[3], False)
            if top[0] >= self._threshold:
                votes[top[1]] += 1
                total[top[1]] = total.get(top[1], 0.0) + top[0]
                if votes[top[1]] >= 2:
                    break
        if not votes:
            return Decision(None, fallback)
        font = max(votes, key=lambda f: (votes[f], total[f]))
        return Decision(font, self.find(gray, names[0], font))

    def find(self, gray: np.ndarray, name: str, font: Font) -> Match | None:
        """決めたフォントだけで探す。ひな形が描けない・絵より大きいときは None。"""
        tmpl = self._template(name, font)
        if tmpl is None:
            return None
        r = self._search(gray, 255 - gray, tmpl, _is_light(gray))
        if r is None:
            return None
        return Match(r[0], r[1], r[2], r[0] >= self._threshold)
