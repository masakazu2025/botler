import 'package:material_ui/material_ui.dart';

import '../settings/app_config.dart' show defaultFontFamily;

/// 数字・期日用の等幅寄りの書体。
const monoFamily = 'Consolas';
const monoStyle = TextStyle(
  fontFamily: monoFamily,
  fontFamilyFallback: ['Cascadia Mono', 'Courier New', 'monospace'],
  fontFeatures: [FontFeature.tabularFigures()],
);

/// クールな配色（ダーク基調・寒色アクセント・フラット・小さい角丸・細い区切り線）。
ThemeData buildTheme(
  Color accent,
  Brightness brightness, {
  String fontFamily = defaultFontFamily,
}) {
  final dark = brightness == Brightness.dark;
  final base = ColorScheme.fromSeed(seedColor: accent, brightness: brightness);
  final scheme = base.copyWith(
    primary: dark
        ? Color.lerp(accent, Colors.white, 0.15)
        : Color.lerp(accent, Colors.black, 0.25),
    surface: dark ? const Color(0xFF0D1117) : const Color(0xFFF6F8FA),
    surfaceContainerLowest: dark ? const Color(0xFF0A0E13) : Colors.white,
    surfaceContainerLow: dark
        ? const Color(0xFF111820)
        : const Color(0xFFFFFFFF),
    surfaceContainer: dark ? const Color(0xFF151C25) : const Color(0xFFEFF2F5),
    surfaceContainerHigh: dark
        ? const Color(0xFF1B2430)
        : const Color(0xFFE6EBF0),
    onSurface: dark ? const Color(0xFFE6EDF3) : const Color(0xFF0F1720),
    onSurfaceVariant: dark ? const Color(0xFF9AA7B4) : const Color(0xFF445160),
    outlineVariant: dark ? const Color(0xFF263241) : const Color(0xFFD0D7DE),
    outline: dark ? const Color(0xFF3B4859) : const Color(0xFF8C98A5),
    error: dark ? const Color(0xFFFF7B72) : const Color(0xFFCF222E),
  );
  final radius = BorderRadius.circular(4);
  final field = OutlineInputBorder(
    borderRadius: radius,
    borderSide: BorderSide(color: scheme.outline),
  );
  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: scheme.surface,
    visualDensity: VisualDensity.compact,
    dividerTheme: DividerThemeData(
      color: scheme.outlineVariant,
      thickness: 1,
      space: 1,
    ),
    appBarTheme: AppBarTheme(
      backgroundColor: scheme.surface,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0,
      shape: Border(bottom: BorderSide(color: scheme.outlineVariant)),
    ),
    cardTheme: CardThemeData(
      color: scheme.surfaceContainerLow,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: radius,
        side: BorderSide(color: scheme.outlineVariant),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      isDense: true,
      border: field,
      enabledBorder: field,
      focusedBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: scheme.primary, width: 1.5),
      ),
      errorBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: scheme.error),
      ),
      focusedErrorBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: scheme.error, width: 1.5),
      ),
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        shape: RoundedRectangleBorder(borderRadius: radius),
        foregroundColor: dark ? const Color(0xFF04141A) : Colors.white,
        backgroundColor: scheme.primary,
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        shape: RoundedRectangleBorder(borderRadius: radius),
        side: BorderSide(color: scheme.outline),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        shape: RoundedRectangleBorder(borderRadius: radius),
      ),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: SegmentedButton.styleFrom(
        shape: RoundedRectangleBorder(borderRadius: radius),
        side: BorderSide(color: scheme.outline),
      ),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: scheme.surfaceContainerHigh,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: radius,
        side: BorderSide(color: scheme.outlineVariant),
      ),
    ),
    checkboxTheme: CheckboxThemeData(
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(3)),
    ),
    textTheme:
        (dark
                ? Typography.material2021().white
                : Typography.material2021().black)
            .apply(
              fontFamily: fontFamily,
              fontFamilyFallback: const ['Yu Gothic UI', 'Meiryo UI'],
            )
            .apply(bodyColor: scheme.onSurface, displayColor: scheme.onSurface),
  );
}
