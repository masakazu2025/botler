import 'package:botler_mockapp/models/category.dart';
import 'package:botler_mockapp/settings/categories.dart';
import 'package:botler_mockapp/settings/csv_parser.dart';
import 'package:botler_mockapp/settings/ini_parser.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('ini', () {
    test('値・コメント・空白・BOM', () {
      final r = parseIni(
        '\uFEFF; 先頭コメント\r\n[List]\r\n  sort = due   ; 並び\r\norder=desc # 向き\r\n\r\n[database]\r\npath=\r\n# x\r\n',
      );
      expect(r['list']!['sort'], 'due');
      expect(r['list']!['order'], 'desc');
      expect(r['database']!['path'], '');
    });
    test('パスの中の # や ; は空白がなければ残る', () {
      final r = parseIni('[database]\npath=C:\\a#b\\x;y.db\n');
      expect(r['database']!['path'], 'C:\\a#b\\x;y.db');
    });
    test('不正な行は無視して落ちない', () {
      expect(parseIni('xxx\n=1\n[open'), isEmpty);
    });
  });

  group('csv', () {
    test('BOM・CRLF・クォート・空行', () {
      final r = parseCsv(
        '\uFEFFid,name,color\r\na,"A, B",#112233\r\n\r\nb,"say ""hi""",#000000',
      );
      expect(r, [
        ['id', 'name', 'color'],
        ['a', 'A, B', '#112233'],
        ['b', 'say "hi"', '#000000'],
      ]);
    });
    test('既定のカテゴリを読める', () {
      final r = parseCategories(defaultCategoriesCsv);
      expect(r.problems, isEmpty);
      expect(r.categories.map((c) => c.name), ['仕事', '家', '買い物', '学習']);
      expect(toHex(r.categories.first.color), '#3B82F6');
    });
    test('不正な行は飛ばすか灰色にして理由を返す', () {
      final r = parseCategories(
        'id,name,color\na,A,red\n,B,#000000\nc,C\nd,D,#FFFFFF\nd,E,#FFFFFF\n',
      );
      expect(r.categories.map((c) => c.id), ['a', 'd']);
      expect(r.categories.first.color, fallbackCategoryColor);
      expect(r.problems.length, 4);
    });
    test('ヘッダーが違えば全部読まない', () {
      final r = parseCategories('a,b,c\n1,2,#000000\n');
      expect(r.categories, isEmpty);
      expect(r.problems, isNotEmpty);
    });
  });
}
