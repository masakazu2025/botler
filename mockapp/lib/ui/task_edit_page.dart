import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../models/task.dart';
import '../settings/app_config.dart';
import '../settings/footer.dart';
import 'app_theme.dart';
import 'confirm_dialog.dart';
import 'footer_bar.dart';
import 'task_controller.dart';

const unknownCategoryLabel = '（不明なカテゴリ）';

/// 新規と編集を兼ねる画面。task が null なら新規。
class TaskEditPage extends StatefulWidget {
  const TaskEditPage({
    super.key,
    required this.controller,
    required this.config,
    this.task,
  });
  final TaskController controller;
  final AppConfig config;
  final Task? task;

  @override
  State<TaskEditPage> createState() => _TaskEditPageState();
}

class _TaskEditPageState extends State<TaskEditPage> {
  final _form = GlobalKey<FormState>();
  late final _title = TextEditingController(text: widget.task?.title ?? '');
  late final _memo = TextEditingController(text: widget.task?.memo ?? '');
  late final _due = TextEditingController(text: widget.task?.due ?? '');
  late final _count = TextEditingController(text: '${widget.task?.count ?? 0}');
  late String? _categoryId = widget.task?.categoryId;
  late bool _done = widget.task?.done ?? false;

  @override
  void dispose() {
    _title.dispose();
    _memo.dispose();
    _due.dispose();
    _count.dispose();
    super.dispose();
  }

  String? _validateTitle(String? v) =>
      (v == null || v.trim().isEmpty) ? 'タイトルを入力してください' : null;

  String? _validateDue(String? v) {
    final s = (v ?? '').trim();
    if (s.isEmpty) return null;
    return parseDate(s) == null ? 'YYYY-MM-DD の形で入力してください' : null;
  }

  String? _validateCount(String? v) {
    final s = (v ?? '').trim();
    final n = RegExp(r'^\d+$').hasMatch(s) ? int.tryParse(s) : null;
    return n == null ? '0 以上の整数を入力してください' : null;
  }

  void _save() {
    if (!_form.currentState!.validate()) return;
    final now = DateTime.now();
    final due = _due.text.trim();
    final old = widget.task;
    final t = Task(
      id: old?.id,
      title: _title.text.trim(),
      memo: _memo.text,
      categoryId: _categoryId,
      due: due.isEmpty ? null : due,
      count: int.parse(_count.text.trim()),
      done: _done,
      created: old?.created ?? now,
      updated: now,
    );
    widget.controller.save(t);
    Navigator.of(context).pop();
  }

  Future<void> _delete() async {
    final t = widget.task!;
    if (await confirmDelete(context, t) && mounted) {
      widget.controller.delete(t.id!);
      Navigator.of(context).pop();
    }
  }

  Future<void> _pickDate() async {
    final cur = parseDate(_due.text.trim()) ?? DateTime.now();
    final d = await showDatePicker(
      context: context,
      initialDate: cur,
      firstDate: DateTime(2000),
      lastDate: DateTime(2100),
    );
    if (d != null) setState(() => _due.text = formatDate(d));
  }

  @override
  Widget build(BuildContext context) {
    final isNew = widget.task == null;
    final cats = widget.controller.categories;
    final unknown =
        _categoryId != null && !cats.any((c) => c.id == _categoryId);
    final bindings = widget.config.footer.of(
      isNew ? FooterScreen.newTask : FooterScreen.edit,
    );
    final actions = <String, VoidCallback>{
      if (isNew) '登録': _save else '更新': _save,
      if (!isNew) '削除': _delete,
      '取消': () => Navigator.of(context).maybePop(),
    };
    return FooterKeys(
      bindings: bindings,
      actions: actions,
      child: CallbackShortcuts(
        bindings: {
          const SingleActivator(LogicalKeyboardKey.keyS, control: true): _save,
          const SingleActivator(LogicalKeyboardKey.escape): () =>
              Navigator.of(context).maybePop(),
        },
        child: Focus(
          autofocus: true,
          child: Scaffold(
            appBar: AppBar(
              title: Text(isNew ? '新規タスク' : 'タスクを編集'),
              automaticallyImplyLeading: false,
            ),
            bottomNavigationBar: FooterBar(
              bindings: bindings,
              actions: actions,
              fontFamily: widget.config.fontFamily,
              fontSize: widget.config.fontSize,
            ),
            body: Align(
              alignment: Alignment.topCenter,
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 640),
                child: SingleChildScrollView(
                  padding: const EdgeInsets.all(24),
                  child: Form(
                    key: _form,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        TextFormField(
                          controller: _title,
                          autofocus: true,
                          decoration: const InputDecoration(labelText: 'タイトル'),
                          validator: _validateTitle,
                        ),
                        const SizedBox(height: 16),
                        TextFormField(
                          controller: _memo,
                          minLines: 3,
                          maxLines: 6,
                          decoration: const InputDecoration(
                            labelText: 'メモ',
                            alignLabelWithHint: true,
                          ),
                        ),
                        const SizedBox(height: 16),
                        Semantics(
                          label: 'カテゴリ',
                          container: true,
                          child: DropdownButtonFormField<String?>(
                            initialValue: _categoryId,
                            decoration: const InputDecoration(
                              labelText: 'カテゴリ',
                            ),
                            items: [
                              const DropdownMenuItem<String?>(
                                value: null,
                                child: Text('（なし）'),
                              ),
                              for (final c in cats)
                                DropdownMenuItem<String?>(
                                  value: c.id,
                                  child: Text(c.name),
                                ),
                              if (unknown)
                                DropdownMenuItem<String?>(
                                  value: _categoryId,
                                  child: const Text(unknownCategoryLabel),
                                ),
                            ],
                            onChanged: (v) => setState(() => _categoryId = v),
                          ),
                        ),
                        const SizedBox(height: 16),
                        Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Expanded(
                              child: TextFormField(
                                controller: _due,
                                style: monoStyle,
                                decoration: InputDecoration(
                                  labelText: '期日（YYYY-MM-DD）',
                                  suffixIcon: IconButton(
                                    tooltip: '日付を選ぶ',
                                    icon: const Icon(
                                      Icons.calendar_month_outlined,
                                    ),
                                    onPressed: _pickDate,
                                  ),
                                ),
                                validator: _validateDue,
                              ),
                            ),
                            const SizedBox(width: 16),
                            Expanded(
                              child: TextFormField(
                                controller: _count,
                                style: monoStyle,
                                keyboardType: TextInputType.number,
                                decoration: const InputDecoration(
                                  labelText: '件数',
                                ),
                                validator: _validateCount,
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 8),
                        Semantics(
                          label: '完了',
                          container: true,
                          child: CheckboxListTile(
                            contentPadding: EdgeInsets.zero,
                            controlAffinity: ListTileControlAffinity.leading,
                            title: const Text('完了'),
                            value: _done,
                            onChanged: (v) =>
                                setState(() => _done = v ?? false),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
