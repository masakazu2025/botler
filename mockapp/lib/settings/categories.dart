import 'package:flutter/painting.dart';

import '../models/category.dart';
import 'csv_parser.dart';

const defaultCategoriesCsv =
    'id,name,color\r\n'
    'work,仕事,#3B82F6\r\n'
    'home,家,#14B8A6\r\n'
    'shopping,買い物,#F59E0B\r\n'
    'study,学習,#A78BFA\r\n';

const fallbackCategoryColor = Color(0xFF8B98A5);

class CategoryLoadResult {
  CategoryLoadResult(this.categories, this.problems);
  final List<Category> categories;
  final List<String> problems;
}

/// csv の中身をカテゴリに変える。不正な行は飛ばすか既定の色にし、理由を problems に入れる。
CategoryLoadResult parseCategories(String text) {
  final rows = parseCsv(text);
  final problems = <String>[];
  final cats = <Category>[];
  if (rows.isEmpty) {
    problems.add('categories.csv：中身がありません');
    return CategoryLoadResult(cats, problems);
  }
  final header = rows.first.map((e) => e.trim().toLowerCase()).toList();
  if (header.length < 3 ||
      header[0] != 'id' ||
      header[1] != 'name' ||
      header[2] != 'color') {
    problems.add('categories.csv：ヘッダーが id,name,color ではありません');
    return CategoryLoadResult(cats, problems);
  }
  final seen = <String>{};
  for (var i = 1; i < rows.length; i++) {
    final r = rows[i];
    final line = i + 1;
    if (r.length < 3) {
      problems.add('categories.csv $line 行目：列が足りないので飛ばしました');
      continue;
    }
    final id = r[0].trim(), name = r[1].trim();
    if (id.isEmpty || name.isEmpty) {
      problems.add('categories.csv $line 行目：id か name が空なので飛ばしました');
      continue;
    }
    if (!seen.add(id)) {
      problems.add('categories.csv $line 行目：id「$id」が重複しているので飛ばしました');
      continue;
    }
    var color = parseHexColor(r[2]);
    if (color == null) {
      problems.add(
        'categories.csv $line 行目：color「${r[2].trim()}」が #RRGGBB ではないので灰色にしました',
      );
      color = fallbackCategoryColor;
    }
    cats.add(Category(id: id, name: name, color: color));
  }
  return CategoryLoadResult(cats, problems);
}
