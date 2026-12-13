/// タスク 1 件。
class Task {
  const Task({
    this.id,
    required this.title,
    this.memo = '',
    this.categoryId,
    this.due,
    this.count = 0,
    this.done = false,
    required this.created,
    required this.updated,
  });

  final int? id;
  final String title;
  final String memo;
  final String? categoryId;

  /// YYYY-MM-DD。なしは null。
  final String? due;
  final int count;
  final bool done;
  final DateTime created;
  final DateTime updated;

  Task copyWith({
    int? id,
    String? title,
    String? memo,
    Object? categoryId = _keep,
    Object? due = _keep,
    int? count,
    bool? done,
    DateTime? created,
    DateTime? updated,
  }) {
    return Task(
      id: id ?? this.id,
      title: title ?? this.title,
      memo: memo ?? this.memo,
      categoryId: identical(categoryId, _keep)
          ? this.categoryId
          : categoryId as String?,
      due: identical(due, _keep) ? this.due : due as String?,
      count: count ?? this.count,
      done: done ?? this.done,
      created: created ?? this.created,
      updated: updated ?? this.updated,
    );
  }

  /// 期日切れ（未完了で、期日が今日より前）。
  bool isOverdue(DateTime now) {
    final d = due;
    if (done || d == null) return false;
    final today = formatDate(now);
    return d.compareTo(today) < 0;
  }
}

const Object _keep = Object();

String formatDate(DateTime d) =>
    '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

/// YYYY-MM-DD を厳密に解釈する。不正なら null。
DateTime? parseDate(String s) {
  final m = RegExp(r'^(\d{4})-(\d{2})-(\d{2})$').firstMatch(s);
  if (m == null) return null;
  final y = int.parse(m[1]!), mo = int.parse(m[2]!), d = int.parse(m[3]!);
  final dt = DateTime(y, mo, d);
  if (dt.year != y || dt.month != mo || dt.day != d) return null;
  return dt;
}
