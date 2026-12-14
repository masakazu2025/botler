import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../models/category.dart';
import '../models/task.dart';
import '../settings/app_config.dart';
import '../settings/footer.dart';
import 'app_theme.dart';
import 'confirm_dialog.dart';
import 'footer_bar.dart';
import 'settings_page.dart';
import 'task_controller.dart';
import 'task_edit_page.dart';

class TaskListPage extends StatefulWidget {
  const TaskListPage({
    super.key,
    required this.controller,
    required this.config,
  });
  final TaskController controller;
  final AppConfig config;

  @override
  State<TaskListPage> createState() => _TaskListPageState();
}

class _TaskListPageState extends State<TaskListPage> {
  final _search = TextEditingController();
  final _searchFocus = FocusNode();
  final _listFocus = FocusNode();
  final _scroll = ScrollController();
  int? _selectedId;

  TaskController get c => widget.controller;

  @override
  void dispose() {
    _search.dispose();
    _searchFocus.dispose();
    _listFocus.dispose();
    _scroll.dispose();
    super.dispose();
  }

  void _edit(Task? t) {
    Navigator.of(context)
        .push(
          MaterialPageRoute<void>(
            builder: (_) =>
                TaskEditPage(controller: c, task: t, config: widget.config),
          ),
        )
        .then((_) {
          if (mounted) _listFocus.requestFocus();
        });
  }

  void _move(int delta) {
    final list = c.visible;
    if (list.isEmpty) return;
    var i = list.indexWhere((t) => t.id == _selectedId);
    i = i < 0
        ? (delta > 0 ? 0 : list.length - 1)
        : (i + delta).clamp(0, list.length - 1);
    setState(() => _selectedId = list[i].id);
    const h = 52.0;
    final target = i * h;
    if (_scroll.hasClients) {
      final pos = _scroll.position;
      if (target < pos.pixels) {
        _scroll.jumpTo(target);
      } else if (target + h > pos.pixels + pos.viewportDimension) {
        _scroll.jumpTo(target + h - pos.viewportDimension);
      }
    }
  }

  Task? get _selected {
    for (final t in c.visible) {
      if (t.id == _selectedId) return t;
    }
    return null;
  }

  Future<void> _deleteSelected() async {
    final t = _selected;
    if (t == null) return;
    if (await confirmDelete(context, t) && mounted) {
      c.delete(t.id!);
      setState(() => _selectedId = null);
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final bindings = widget.config.footer.of(FooterScreen.list);
    final actions = <String, VoidCallback>{
      '新規': () => _edit(null),
      '編集': () {
        final t = _selected;
        if (t != null) _edit(t);
      },
      '削除': _deleteSelected,
      '検索': () => _searchFocus.requestFocus(),
      '設定': _openSettings,
    };
    return FooterKeys(
      bindings: bindings,
      actions: actions,
      child: CallbackShortcuts(
        bindings: {
          const SingleActivator(LogicalKeyboardKey.keyF, control: true): () =>
              _searchFocus.requestFocus(),
        },
        child: Scaffold(
          appBar: AppBar(title: const Text('タスク')),
          bottomNavigationBar: FooterBar(
            bindings: bindings,
            actions: actions,
            fontFamily: widget.config.fontFamily,
            fontSize: widget.config.fontSize,
          ),
          body: ListenableBuilder(
            listenable: c,
            builder: (context, _) {
              final list = c.visible;
              return Column(
                children: [
                  _filterBar(scheme),
                  Divider(color: scheme.outlineVariant),
                  _header(scheme, list.length),
                  Divider(color: scheme.outlineVariant),
                  Expanded(
                    child: Semantics(
                      label: 'タスク一覧',
                      container: true,
                      child: CallbackShortcuts(
                        bindings: {
                          const SingleActivator(
                            LogicalKeyboardKey.arrowDown,
                          ): () =>
                              _move(1),
                          const SingleActivator(
                            LogicalKeyboardKey.arrowUp,
                          ): () =>
                              _move(-1),
                          const SingleActivator(LogicalKeyboardKey.enter): () =>
                              _edit(_selected),
                          const SingleActivator(LogicalKeyboardKey.delete):
                              _deleteSelected,
                        },
                        child: Focus(
                          focusNode: _listFocus,
                          autofocus: true,
                          child: list.isEmpty
                              ? Center(
                                  child: Text(
                                    c.totalCount == 0
                                        ? 'タスクがありません。フッターの「新規」で追加できます'
                                        : '条件に合うタスクがありません',
                                    style: TextStyle(
                                      color: scheme.onSurfaceVariant,
                                    ),
                                  ),
                                )
                              : ListView.builder(
                                  controller: _scroll,
                                  itemExtent: 52,
                                  itemCount: list.length,
                                  itemBuilder: (_, i) => _row(list[i], scheme),
                                ),
                        ),
                      ),
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ),
    );
  }

  void _openSettings() {
    Navigator.of(context)
        .push(
          MaterialPageRoute<void>(
            builder: (_) => SettingsPage(config: widget.config),
          ),
        )
        .then((_) {
          if (mounted) _listFocus.requestFocus();
        });
  }

  Widget _filterBar(ColorScheme scheme) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      child: Row(
        children: [
          Expanded(
            flex: 3,
            child: TextField(
              controller: _search,
              focusNode: _searchFocus,
              decoration: InputDecoration(
                labelText: 'タイトル・メモで検索',
                prefixIcon: const Icon(Icons.search, size: 20),
                suffixIcon: _search.text.isEmpty
                    ? null
                    : IconButton(
                        tooltip: '検索を消す',
                        icon: const Icon(Icons.close, size: 18),
                        onPressed: () {
                          _search.clear();
                          c.query = '';
                        },
                      ),
              ),
              onChanged: (v) => c.query = v,
              onSubmitted: (_) => _listFocus.requestFocus(),
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            flex: 2,
            child: Semantics(
              label: 'カテゴリで絞り込み',
              container: true,
              child: DropdownButtonFormField<String?>(
                key: ValueKey(c.categoryId),
                initialValue: c.categoryId,
                decoration: const InputDecoration(labelText: 'カテゴリ'),
                items: [
                  const DropdownMenuItem<String?>(
                    value: null,
                    child: Text('すべて'),
                  ),
                  for (final cat in c.categories)
                    DropdownMenuItem<String?>(
                      value: cat.id,
                      child: Text(cat.name),
                    ),
                ],
                onChanged: (v) => c.categoryId = v,
              ),
            ),
          ),
          const SizedBox(width: 12),
          Semantics(
            label: '状態で絞り込み',
            container: true,
            child: SegmentedButton<StatusFilter>(
              showSelectedIcon: false,
              segments: const [
                ButtonSegment(value: StatusFilter.all, label: Text('すべて')),
                ButtonSegment(value: StatusFilter.open, label: Text('未完了')),
                ButtonSegment(value: StatusFilter.done, label: Text('完了')),
              ],
              selected: {c.status},
              onSelectionChanged: (s) => c.status = s.first,
            ),
          ),
        ],
      ),
    );
  }

  Widget _header(ColorScheme scheme, int shown) {
    final style = TextStyle(
      fontSize: 12,
      color: scheme.onSurfaceVariant,
      fontWeight: FontWeight.w600,
    );
    return Container(
      color: scheme.surfaceContainer,
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: Row(
        children: [
          const SizedBox(width: 44),
          Expanded(
            child: Text('タイトル　（$shown / ${c.totalCount} 件表示）', style: style),
          ),
          SizedBox(width: 130, child: Text('カテゴリ', style: style)),
          SizedBox(width: 110, child: Text('期日', style: style)),
          SizedBox(
            width: 60,
            child: Text('件数', textAlign: TextAlign.right, style: style),
          ),
        ],
      ),
    );
  }

  Widget _row(Task t, ColorScheme scheme) {
    final now = DateTime.now();
    final overdue = t.isOverdue(now);
    final selected = t.id == _selectedId;
    final cat = c.categoryOf(t.categoryId);
    return Semantics(
      label: 'タスク ${t.title}',
      selected: selected,
      container: true,
      child: Material(
        color: selected
            ? scheme.primary.withValues(alpha: 0.14)
            : Colors.transparent,
        child: InkWell(
          canRequestFocus: false,
          onTap: () {
            setState(() => _selectedId = t.id);
            _edit(t);
          },
          child: Container(
            decoration: BoxDecoration(
              border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Row(
              children: [
                SizedBox(
                  width: 44,
                  child: ExcludeFocus(
                    child: Checkbox(
                      value: t.done,
                      onChanged: (v) => c.setDone(t.id!, v ?? false),
                    ),
                  ),
                ),
                Expanded(
                  child: Text(
                    t.title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      decoration: t.done ? TextDecoration.lineThrough : null,
                      color: t.done
                          ? scheme.onSurfaceVariant
                          : scheme.onSurface,
                    ),
                  ),
                ),
                SizedBox(width: 130, child: _chip(t.categoryId, cat, scheme)),
                SizedBox(
                  width: 110,
                  child: FittedBox(
                    fit: BoxFit.scaleDown,
                    alignment: Alignment.centerLeft,
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        if (overdue)
                          Icon(
                            Icons.error_outline,
                            size: 14,
                            color: scheme.error,
                          ),
                        if (overdue) const SizedBox(width: 4),
                        Text(
                          t.due ?? '—',
                          style: monoStyle.copyWith(
                            color: overdue
                                ? scheme.error
                                : scheme.onSurfaceVariant,
                            fontWeight: overdue
                                ? FontWeight.w700
                                : FontWeight.w400,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
                SizedBox(
                  width: 60,
                  child: Text(
                    '${t.count}',
                    textAlign: TextAlign.right,
                    style: monoStyle,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _chip(String? id, Category? cat, ColorScheme scheme) {
    if (id == null) return const SizedBox.shrink();
    final color = cat?.color ?? fallbackChipColor;
    final dark = Theme.of(context).brightness == Brightness.dark;
    final fg = dark
        ? Color.lerp(color, Colors.white, 0.35)!
        : Color.lerp(color, Colors.black, 0.4)!;
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
        decoration: BoxDecoration(
          color: color.withValues(alpha: 0.18),
          border: Border.all(color: color.withValues(alpha: 0.6)),
          borderRadius: BorderRadius.circular(3),
        ),
        child: Text(
          cat?.name ?? unknownCategoryLabel,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(fontSize: 12, color: fg),
        ),
      ),
    );
  }
}

const fallbackChipColor = Color(0xFF8B98A5);
