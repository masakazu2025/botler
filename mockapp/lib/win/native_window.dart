import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:win32/win32.dart';

HWND _findWindow() {
  var hwnd = GetActiveWindow();
  if (hwnd.address != 0) return hwnd;
  final cls = 'FLUTTER_RUNNER_WIN32_WINDOW'.toNativeUtf16();
  try {
    return FindWindow(PCWSTR(cls), null).value;
  } finally {
    calloc.free(cls);
  }
}

/// Windows のタイトルバーの題名を変える（win32 API の SetWindowText）。
void setNativeWindowTitle(String title) {
  if (!Platform.isWindows) return;
  final text = title.toNativeUtf16();
  try {
    final hwnd = _findWindow();
    if (hwnd.address != 0) SetWindowText(hwnd, PCWSTR(text));
  } catch (_) {
  } finally {
    calloc.free(text);
  }
}
