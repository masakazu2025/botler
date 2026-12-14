import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../settings/footer.dart';

const _fKeys = <LogicalKeyboardKey>[
  LogicalKeyboardKey.f1,
  LogicalKeyboardKey.f2,
  LogicalKeyboardKey.f3,
  LogicalKeyboardKey.f4,
  LogicalKeyboardKey.f5,
  LogicalKeyboardKey.f6,
  LogicalKeyboardKey.f7,
  LogicalKeyboardKey.f8,
  LogicalKeyboardKey.f9,
  LogicalKeyboardKey.f10,
  LogicalKeyboardKey.f11,
  LogicalKeyboardKey.f12,
];

/// ファンクションキーを、今の画面のフッターの割り当てどおりにボタンの働きへつなぐ。
/// 割り当てのないキーは何もしない。
class FooterKeys extends StatelessWidget {
  const FooterKeys({
    super.key,
    required this.bindings,
    required this.actions,
    required this.child,
  });
  final List<FooterBinding> bindings;

  /// ボタン名 → 働き。
  final Map<String, VoidCallback> actions;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return CallbackShortcuts(
      bindings: {
        for (final b in bindings)
          if (actions[b.button] != null)
            SingleActivator(_fKeys[b.key - 1], shift: b.shift):
                actions[b.button]!,
      },
      child: child,
    );
  }
}

/// 画面の下端のフッター。2 段 × 12 スロットで、幅は等分（中身の幅 ÷ 12）、1 段の高さは [footerRowHeight]。
class FooterBar extends StatelessWidget {
  const FooterBar({
    super.key,
    required this.bindings,
    required this.actions,
    required this.fontFamily,
    required this.fontSize,
  });
  final List<FooterBinding> bindings;
  final Map<String, VoidCallback> actions;

  /// ボタンの文字の書体と大きさ（settings.ini の [font]）。
  final String fontFamily;
  final int fontSize;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      label: 'フッター',
      container: true,
      explicitChildNodes: true,
      child: Container(
        height: footerHeight,
        color: scheme.surfaceContainer,
        // 枠線は中身の位置を動かさないよう、手前に重ねて描く
        foregroundDecoration: BoxDecoration(
          border: Border(top: BorderSide(color: scheme.outlineVariant)),
        ),
        child: LayoutBuilder(
          builder: (context, box) {
            final w = box.maxWidth / footerSlotCount;
            return Stack(
              children: [
                for (final b in bindings)
                  Positioned(
                    left: (b.slot - 1) * w,
                    top: (b.row - 1) * footerRowHeight,
                    width: w,
                    height: footerRowHeight,
                    child: _slot(context, b),
                  ),
              ],
            );
          },
        ),
      ),
    );
  }

  Widget _slot(BuildContext context, FooterBinding b) {
    final scheme = Theme.of(context).colorScheme;
    final onTap = actions[b.button];
    return Padding(
      padding: const EdgeInsets.all(3),
      child: Semantics(
        label: b.button,
        button: true,
        enabled: onTap != null,
        container: true,
        excludeSemantics: true,
        onTap: onTap,
        child: ExcludeFocus(
          child: OutlinedButton(
            style: OutlinedButton.styleFrom(
              padding: EdgeInsets.zero,
              minimumSize: Size.zero,
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(3),
              ),
              side: BorderSide(color: scheme.outlineVariant),
            ),
            onPressed: onTap,
            child: FittedBox(
              fit: BoxFit.scaleDown,
              child: Text(
                '${b.keyLabel} ${b.button}',
                maxLines: 1,
                style: TextStyle(
                  fontFamily: fontFamily,
                  fontSize: fontSize.toDouble(),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
