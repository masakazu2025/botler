import 'dart:io';

import 'package:win32_registry/win32_registry.dart';

/// HKCU\Software\botler\mockapp の REG_SZ 値を読む。書き込みはしない。
abstract class RegistryReader {
  static const keyPath = r'Software\botler\mockapp';

  /// 値がなければ（キーがなくても）null。
  String? read(String name);
}

class WindowsRegistryReader implements RegistryReader {
  @override
  String? read(String name) {
    if (!Platform.isWindows) return null;
    RegistryKey? key;
    try {
      key = CURRENT_USER.open(RegistryReader.keyPath); // 既定は読み取り専用
      return key.getString(name);
    } catch (_) {
      return null;
    } finally {
      key?.close();
    }
  }
}

/// テスト用。
class FakeRegistryReader implements RegistryReader {
  FakeRegistryReader([this.values = const {}]);
  final Map<String, String> values;
  @override
  String? read(String name) => values[name];
}
