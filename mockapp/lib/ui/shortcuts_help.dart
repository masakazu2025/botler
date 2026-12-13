import 'package:material_ui/material_ui.dart';

import 'app_theme.dart';

const shortcutList = <(String, String)>[
  ('Ctrl+N', '新規タスク'),
  ('Ctrl+F', '絞り込み欄へフォーカス'),
  ('↑ / ↓', '一覧の行を選ぶ'),
  ('Enter', '選んだタスクを編集'),
  ('Delete', '選んだタスクを削除（確認あり）'),
  ('Ctrl+S', '保存（編集画面）'),
  ('Esc', '編集画面を閉じる'),
  ('F1', 'このヘルプ'),
];

Future<void> showShortcutsHelp(BuildContext context) {
  return showDialog<void>(
    context: context,
    builder: (ctx) => Semantics(
      label: 'ショートカット一覧',
      scopesRoute: true,
      explicitChildNodes: true,
      child: AlertDialog(
        title: const Text('ショートカット'),
        content: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final (k, d) in shortcutList)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Row(
                    children: [
                      SizedBox(
                        width: 90,
                        child: Text(
                          k,
                          style: monoStyle.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                      Expanded(child: Text(d)),
                    ],
                  ),
                ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('閉じる'),
          ),
        ],
      ),
    ),
  );
}
