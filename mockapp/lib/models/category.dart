import 'dart:ui';

/// categories.csv の 1 行。
class Category {
  const Category({required this.id, required this.name, required this.color});
  final String id;
  final String name;
  final Color color;
}

/// '#RRGGBB' を解釈する。不正なら null。
Color? parseHexColor(String s) {
  final m = RegExp(r'^#([0-9a-fA-F]{6})$').firstMatch(s.trim());
  if (m == null) return null;
  return Color(0xFF000000 | int.parse(m[1]!, radix: 16));
}

String toHex(Color c) {
  String h(double v) => (v * 255).round().toRadixString(16).padLeft(2, '0');
  return '#${h(c.r)}${h(c.g)}${h(c.b)}'.toUpperCase();
}
