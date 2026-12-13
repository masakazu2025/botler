import 'package:sqlite3/sqlite3.dart';

import '../models/task.dart';

/// タスクの保存先。テストでは差し替える。
abstract class TaskRepository {
  List<Task> all();

  /// id が null なら追加、あれば更新。保存した Task を返す。
  Task save(Task task);
  void delete(int id);
  void setDone(int id, bool done);
}

class InMemoryTaskRepository implements TaskRepository {
  InMemoryTaskRepository([Iterable<Task> initial = const []]) {
    for (final t in initial) {
      save(t);
    }
  }
  final Map<int, Task> _rows = {};
  int _next = 1;

  @override
  List<Task> all() => _rows.values.toList();

  @override
  Task save(Task task) {
    final id = task.id ?? _next++;
    final saved = task.copyWith(id: id);
    _rows[id] = saved;
    if (id >= _next) _next = id + 1;
    return saved;
  }

  @override
  void delete(int id) => _rows.remove(id);

  @override
  void setDone(int id, bool done) {
    final t = _rows[id];
    if (t != null) _rows[id] = t.copyWith(done: done, updated: DateTime.now());
  }
}

class SqliteTaskRepository implements TaskRepository {
  SqliteTaskRepository(this._db) {
    _db.execute('''
      CREATE TABLE IF NOT EXISTS tasks (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        title TEXT NOT NULL,
        memo TEXT NOT NULL DEFAULT '',
        category_id TEXT,
        due TEXT,
        count INTEGER NOT NULL DEFAULT 0,
        done INTEGER NOT NULL DEFAULT 0,
        created TEXT NOT NULL,
        updated TEXT NOT NULL
      )''');
  }

  /// path が ':memory:' ならメモリ上の DB。
  factory SqliteTaskRepository.open(String path) => SqliteTaskRepository(
    path == ':memory:' ? sqlite3.openInMemory() : sqlite3.open(path),
  );

  final Database _db;

  Task _fromRow(Row r) => Task(
    id: r['id'] as int,
    title: r['title'] as String,
    memo: r['memo'] as String,
    categoryId: r['category_id'] as String?,
    due: r['due'] as String?,
    count: r['count'] as int,
    done: (r['done'] as int) != 0,
    created: DateTime.parse(r['created'] as String),
    updated: DateTime.parse(r['updated'] as String),
  );

  @override
  List<Task> all() => _db.select('SELECT * FROM tasks').map(_fromRow).toList();

  @override
  Task save(Task t) {
    if (t.id == null) {
      _db.execute(
        'INSERT INTO tasks (title, memo, category_id, due, count, done, created, updated) VALUES (?,?,?,?,?,?,?,?)',
        [
          t.title,
          t.memo,
          t.categoryId,
          t.due,
          t.count,
          t.done ? 1 : 0,
          t.created.toIso8601String(),
          t.updated.toIso8601String(),
        ],
      );
      return t.copyWith(id: _db.lastInsertRowId);
    }
    _db.execute(
      'UPDATE tasks SET title=?, memo=?, category_id=?, due=?, count=?, done=?, updated=? WHERE id=?',
      [
        t.title,
        t.memo,
        t.categoryId,
        t.due,
        t.count,
        t.done ? 1 : 0,
        t.updated.toIso8601String(),
        t.id,
      ],
    );
    return t;
  }

  @override
  void delete(int id) => _db.execute('DELETE FROM tasks WHERE id=?', [id]);

  @override
  void setDone(int id, bool done) => _db.execute(
    'UPDATE tasks SET done=?, updated=? WHERE id=?',
    [done ? 1 : 0, DateTime.now().toIso8601String(), id],
  );
}
