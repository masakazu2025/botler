import 'package:flutter/foundation.dart' hide Category;

import '../db/task_repository.dart';
import '../models/category.dart';
import '../models/task.dart';
import '../settings/app_config.dart';

/// タスクの一覧と絞り込みの状態。
class TaskController extends ChangeNotifier {
  TaskController({
    required this.repo,
    required this.categories,
    this.sort = SortKey.due,
    this.ascending = true,
    StatusFilter status = StatusFilter.open,
  }) {
    _status = status;
    _all = repo.all();
  }

  final TaskRepository repo;
  final List<Category> categories;
  late List<Task> _all;
  String _query = '';
  String? _categoryId;
  late StatusFilter _status;
  final SortKey sort;
  final bool ascending;

  String get query => _query;
  String? get categoryId => _categoryId;
  StatusFilter get status => _status;
  int get totalCount => _all.length;

  set query(String v) {
    _query = v;
    notifyListeners();
  }

  set categoryId(String? v) {
    _categoryId = v;
    notifyListeners();
  }

  set status(StatusFilter v) {
    _status = v;
    notifyListeners();
  }

  Category? categoryOf(String? id) {
    if (id == null) return null;
    for (final c in categories) {
      if (c.id == id) return c;
    }
    return null;
  }

  List<Task> get visible {
    final q = _query.trim().toLowerCase();
    final list = _all.where((t) {
      if (_status == StatusFilter.open && t.done) return false;
      if (_status == StatusFilter.done && !t.done) return false;
      if (_categoryId != null && t.categoryId != _categoryId) return false;
      if (q.isNotEmpty &&
          !t.title.toLowerCase().contains(q) &&
          !t.memo.toLowerCase().contains(q)) {
        return false;
      }
      return true;
    }).toList();
    int cmp(Task a, Task b) {
      switch (sort) {
        case SortKey.due:
          // 期日なしは常に最後
          if (a.due == null && b.due == null) return 0;
          if (a.due == null) return 1;
          if (b.due == null) return -1;
          return a.due!.compareTo(b.due!);
        case SortKey.created:
          return a.created.compareTo(b.created);
        case SortKey.title:
          return a.title.toLowerCase().compareTo(b.title.toLowerCase());
      }
    }

    list.sort((a, b) {
      var r = cmp(a, b);
      if (sort == SortKey.due && (a.due == null || b.due == null)) {
        // 期日なしを最後に置く並びは order に左右されない
      } else if (!ascending) {
        r = -r;
      }
      return r != 0 ? r : (a.id ?? 0).compareTo(b.id ?? 0);
    });
    return list;
  }

  void save(Task t) {
    repo.save(t);
    _all = repo.all();
    notifyListeners();
  }

  void delete(int id) {
    repo.delete(id);
    _all = repo.all();
    notifyListeners();
  }

  void setDone(int id, bool done) {
    repo.setDone(id, done);
    _all = repo.all();
    notifyListeners();
  }
}
