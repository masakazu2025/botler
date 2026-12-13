import 'package:material_ui/material_ui.dart';

import '../models/task.dart';

Future<bool> confirmDelete(BuildContext context, Task t) async {
  final r = await showDialog<bool>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: const Text('タスクを削除'),
      content: Text('「${t.title}」を削除します。元に戻せません。'),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(ctx, false),
          child: const Text('キャンセル'),
        ),
        FilledButton(
          style: FilledButton.styleFrom(
            backgroundColor: Theme.of(ctx).colorScheme.error,
            foregroundColor: Colors.white,
          ),
          onPressed: () => Navigator.pop(ctx, true),
          child: const Text('削除'),
        ),
      ],
    ),
  );
  return r ?? false;
}
