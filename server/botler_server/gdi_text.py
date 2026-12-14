"""Windows の GDI で文字を描く（業務アプリと同じ描き方）。標準ライブラリの ctypes と numpy だけ。

戻りは、文字のある所だけに切り詰めた、白地に黒のグレー画像（uint8）。描けない・字が無いときは None。
"""

import ctypes
import sys
from ctypes import wintypes as wt

import numpy as np

_ANTIALIASED_QUALITY = 4
_FW_NORMAL = 400
_DEFAULT_CHARSET = 1  # DEFAULT_CHARSET
_PAD = 4


class _BitmapInfoHeader(ctypes.Structure):
    _fields_ = [
        ("biSize", wt.DWORD),
        ("biWidth", wt.LONG),
        ("biHeight", wt.LONG),
        ("biPlanes", wt.WORD),
        ("biBitCount", wt.WORD),
        ("biCompression", wt.DWORD),
        ("biSizeImage", wt.DWORD),
        ("biXPelsPerMeter", wt.LONG),
        ("biYPelsPerMeter", wt.LONG),
        ("biClrUsed", wt.DWORD),
        ("biClrImportant", wt.DWORD),
    ]


def _apis():
    gdi = ctypes.WinDLL("gdi32", use_last_error=True)
    user = ctypes.WinDLL("user32", use_last_error=True)
    h = wt.HANDLE
    gdi.CreateCompatibleDC.restype = h
    gdi.CreateCompatibleDC.argtypes = [h]
    gdi.CreateFontW.restype = h
    gdi.CreateFontW.argtypes = [ctypes.c_int] * 5 + [wt.DWORD] * 8 + [wt.LPCWSTR]
    gdi.SelectObject.restype = h
    gdi.SelectObject.argtypes = [h, h]
    gdi.GetTextExtentPoint32W.argtypes = [h, wt.LPCWSTR, ctypes.c_int, ctypes.POINTER(wt.SIZE)]
    gdi.CreateDIBSection.restype = h
    gdi.CreateDIBSection.argtypes = [
        h,
        ctypes.c_void_p,
        wt.UINT,
        ctypes.POINTER(ctypes.c_void_p),
        h,
        wt.DWORD,
    ]
    gdi.CreateSolidBrush.restype = h
    gdi.CreateSolidBrush.argtypes = [wt.DWORD]
    gdi.SetBkMode.argtypes = [h, ctypes.c_int]
    gdi.SetTextColor.argtypes = [h, wt.DWORD]
    gdi.TextOutW.argtypes = [h, ctypes.c_int, ctypes.c_int, wt.LPCWSTR, ctypes.c_int]
    gdi.DeleteObject.argtypes = [h]
    gdi.DeleteDC.argtypes = [h]
    user.FillRect.argtypes = [h, ctypes.POINTER(wt.RECT), h]
    return gdi, user


_api = None


def gdi_render(text: str, family: str, size: int) -> np.ndarray | None:
    """text を family・size（文字の高さ、物理ピクセル）で描いた、白地に黒のグレー画像。"""
    global _api
    if sys.platform != "win32" or not text:
        return None
    if _api is None:
        _api = _apis()
    gdi, user = _api
    hdc = gdi.CreateCompatibleDC(None)
    font = gdi.CreateFontW(
        -size, 0, 0, 0, _FW_NORMAL, 0, 0, 0, _DEFAULT_CHARSET, 0, 0, _ANTIALIASED_QUALITY, 0, family
    )
    old_font = gdi.SelectObject(hdc, font)
    dib = brush = old_bmp = None
    try:
        ext = wt.SIZE()
        gdi.GetTextExtentPoint32W(hdc, text, len(text), ctypes.byref(ext))
        w, h = ext.cx + _PAD * 2, ext.cy + _PAD * 2
        if w <= 0 or h <= 0:
            return None
        bmi = _BitmapInfoHeader(ctypes.sizeof(_BitmapInfoHeader), w, -h, 1, 32, 0, 0, 0, 0, 0, 0)
        bits = ctypes.c_void_p()
        dib = gdi.CreateDIBSection(hdc, ctypes.byref(bmi), 0, ctypes.byref(bits), None, 0)
        if not dib or not bits.value:
            return None
        old_bmp = gdi.SelectObject(hdc, dib)
        brush = gdi.CreateSolidBrush(0xFFFFFF)
        user.FillRect(hdc, ctypes.byref(wt.RECT(0, 0, w, h)), brush)
        gdi.SetBkMode(hdc, 1)  # TRANSPARENT
        gdi.SetTextColor(hdc, 0x000000)
        gdi.TextOutW(hdc, _PAD, _PAD, text, len(text))
        gdi.GdiFlush()
        raw = (ctypes.c_ubyte * (w * h * 4)).from_address(bits.value)
        bgra = np.frombuffer(raw, np.uint8).reshape(h, w, 4)
        gray = bgra[:, :, :3].mean(axis=2).astype(np.uint8)  # 新しい配列（GDI のメモリのコピー）
    finally:
        if old_bmp:
            gdi.SelectObject(hdc, old_bmp)
        gdi.SelectObject(hdc, old_font)
        for obj in (dib, brush, font):
            if obj:
                gdi.DeleteObject(obj)
        gdi.DeleteDC(hdc)
    ys, xs = np.where(gray < 245)
    if len(xs) == 0:
        return None
    return np.ascontiguousarray(gray[ys.min() : ys.max() + 1, xs.min() : xs.max() + 1])
