/// 小さな ini パーサー。セクション名と キー名は小文字にそろえる。
/// `;` と `#` のコメント（行頭、または空白のあと）、前後の空白、UTF-8 の BOM を許す。
Map<String, Map<String, String>> parseIni(String text) {
  if (text.startsWith('﻿')) text = text.substring(1);
  final result = <String, Map<String, String>>{};
  var section = '';
  for (var line in text.split(RegExp(r'\r\n|\r|\n'))) {
    line = line.trim();
    if (line.isEmpty || line.startsWith(';') || line.startsWith('#')) continue;
    if (line.startsWith('[')) {
      final end = line.indexOf(']');
      if (end > 0) {
        section = line.substring(1, end).trim().toLowerCase();
        result.putIfAbsent(section, () => {});
      }
      continue;
    }
    final eq = line.indexOf('=');
    if (eq <= 0) continue;
    final key = line.substring(0, eq).trim().toLowerCase();
    var value = line.substring(eq + 1);
    final c = RegExp(r'\s[;#]').firstMatch(value);
    if (c != null) value = value.substring(0, c.start);
    result.putIfAbsent(section, () => {})[key] = value.trim();
  }
  return result;
}
