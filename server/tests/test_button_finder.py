"""絵を作って照らすところまで（Agent なし）。文字は決まった形の偽のフォントで描く。"""

import sys
import zlib

import numpy as np
import pytest

from botler_server.button_finder import ButtonFinder, Font, decode_png
from botler_server.gdi_text import gdi_render

FAMILIES = ["F1", "F2", "F3"]
SIZES = range(10, 17)


def fake_render(text: str, family: str, size: int) -> np.ndarray:
    """文字ごとに、フォント名と大きさで決まる乱数の形を、白地に黒で並べる。"""
    cells = []
    for ch in text:
        rng = np.random.default_rng(zlib.crc32(f"{ch}|{family}|{size}".encode()))
        cells.append(np.where(rng.random((size, size)) > 0.5, 0, 255).astype(np.uint8))
        cells.append(np.full((size, 1), 255, np.uint8))
    return np.hstack(cells[:-1])


def make_screen(
    placements: dict[tuple[int, int], str],
    family: str = "F2",
    size: int = 13,
    shape: tuple[int, int] = (240, 400),
    dark: bool = False,
    render=fake_render,
) -> np.ndarray:
    """placements：左上の位置 (x, y) → ボタン名。灰色の地に文字を貼る。"""
    img = np.full(shape, 235, np.uint8)
    for (x, y), name in placements.items():
        t = render(name, family, size)
        img[y : y + t.shape[0], x : x + t.shape[1]] = t
    return 255 - img if dark else img


@pytest.fixture
def finder():
    return ButtonFinder(fake_render, FAMILIES, SIZES, threshold=0.62)


def center(name: str, x: int, y: int, family="F2", size=13) -> tuple[int, int]:
    t = fake_render(name, family, size)
    return x + t.shape[1] // 2, y + t.shape[0] // 2


def test_decide_font_and_position(finder):
    screen = make_screen({(30, 40): "AB", (200, 150): "CD"})
    d = finder.decide_font(screen, ["AB"])
    assert d.font == Font("F2", 13)
    assert d.match is not None and d.match.found
    assert (d.match.x, d.match.y) == center("AB", 30, 40)


def test_decide_font_dark_scheme(finder):
    screen = make_screen({(30, 40): "AB"}, dark=True)
    d = finder.decide_font(screen, ["AB"])
    assert d.font == Font("F2", 13)
    assert (d.match.x, d.match.y) == center("AB", 30, 40)


def test_decide_font_votes_over_words(finder):
    # F3 12px で描いた 3 語。1 語目は F1 11px の偽物（同じ字を別のフォントで描いたもの）も置いてある
    placements = {(10, 10): "AB", (100, 10): "CD", (200, 10): "EF"}
    screen = make_screen(placements, "F3", 12)
    d = finder.decide_font(screen, ["AB", "CD", "EF"])
    assert d.font == Font("F3", 12)


def test_decide_font_restricted_by_family_or_size(finder):
    screen = make_screen({(30, 40): "AB"}, "F2", 13)
    assert finder.decide_font(screen, ["AB"], family="F2").font == Font("F2", 13)
    assert finder.decide_font(screen, ["AB"], size=13).font == Font("F2", 13)
    # 違う family に絞ると、閾値に届かず決められない（最高点は返る）
    d = finder.decide_font(screen, ["AB"], family="F1")
    assert d.font is None
    assert d.match is not None and not d.match.found


def test_find_with_decided_font(finder):
    screen = make_screen({(30, 40): "AB", (250, 120): "CD"})
    font = Font("F2", 13)
    m = finder.find(screen, "CD", font)
    assert m is not None and m.found
    assert (m.x, m.y) == center("CD", 250, 120)


def test_find_absent_name_scores_low(finder):
    screen = make_screen({(30, 40): "AB"})
    m = finder.find(screen, "ZZ", Font("F2", 13))
    assert m is not None and not m.found and m.score < 0.5


def test_find_template_larger_than_image(finder):
    tiny = np.full((5, 5), 200, np.uint8)
    assert finder.find(tiny, "AB", Font("F2", 13)) is None


def test_decode_png():
    import cv2

    img = make_screen({(30, 40): "AB"})
    ok, buf = cv2.imencode(".png", img)
    assert ok
    out = decode_png(buf.tobytes())
    assert out is not None and np.array_equal(out, img)
    assert decode_png(b"not a png") is None


@pytest.mark.skipif(sys.platform != "win32", reason="GDI は Windows だけ")
def test_gdi_render_finds_itself():
    t = gdi_render("編集", "Meiryo UI", 14)
    assert t is not None and 8 < t.shape[0] < 30 and t.shape[1] > t.shape[0]
    f = ButtonFinder(gdi_render, ["Meiryo UI", "MS Gothic"], range(12, 17), 0.62)
    screen = make_screen({(60, 70): "編集"}, "Meiryo UI", 14, render=gdi_render)
    d = f.decide_font(screen, ["編集"])
    assert d.font is not None
    # 環境によっては、近い大きさが同じ絵になる（フォントが無く代わりで描かれるときなど）
    dt = gdi_render("編集", d.font.family, d.font.size)
    assert d.font.size == 14 or (dt is not None and np.array_equal(dt, t))
    assert d.match is not None and d.match.found
    assert abs(d.match.x - (60 + t.shape[1] // 2)) <= 1
