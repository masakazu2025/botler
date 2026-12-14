import 'dart:io';

import 'package:botler_mockapp/settings/app_config.dart';
import 'package:botler_mockapp/settings/footer.dart';
import 'package:botler_mockapp/settings/registry_reader.dart';
import 'package:material_ui/material_ui.dart' show ThemeMode;
import 'package:flutter_test/flutter_test.dart';

void main() {
  late Directory dir;
  setUp(() => dir = Directory.systemTemp.createTempSync('mockapp_test'));
  tearDown(() => dir.deleteSync(recursive: true));

  test('何もなければ既定値のファイルを作る', () {
    final base = '${dir.path}/sub';
    final c = loadConfig(registry: FakeRegistryReader(), baseDir: base);
    expect(File('$base/settings.ini').existsSync(), isTrue);
    expect(File('$base/categories.csv').existsSync(), isTrue);
    expect(c.themeMode, ThemeMode.system);
    expect(c.windowTitle, defaultWindowTitle);
    expect(c.sort, SortKey.due);
    expect(c.defaultStatus, StatusFilter.open);
    expect(c.startMaximized, isFalse);
    expect(
      (c.windowX, c.windowY, c.windowWidth, c.windowHeight),
      (0, 0, 1280, 800),
    );
    expect((c.fontFamily, c.fontSize), ('Yu Gothic UI', 13));
    expect(File('$base/footer.csv').existsSync(), isTrue);
    expect(c.footer.usedDefault.values.every((v) => !v), isTrue);
    expect(c.footer.of(FooterScreen.list).length, 5);
    expect(c.categories.length, 4);
    expect(c.problems, isEmpty);
    expect(c.registryEntries.every((e) => e.source == '既定値'), isTrue);
  });

  test('レジストリと ini の値を読む', () {
    File('${dir.path}/settings.ini').writeAsStringSync(
      '[list]\nsort=title\norder=desc\ndefault_status=all\n[database]\npath=D:\\x.db\n[window]\nx=10\ny=-20\nwidth=900\nheight=600\nmaximized=true\n',
    );
    final c = loadConfig(
      registry: FakeRegistryReader({
        'Theme': 'dark',
        'AccentColor': '#112233',
        'WindowTitle': '題名',
      }),
      baseDir: dir.path,
    );
    expect(c.themeMode, ThemeMode.dark);
    expect(c.windowTitle, '題名');
    expect(c.sort, SortKey.title);
    expect(c.ascending, isFalse);
    expect(c.defaultStatus, StatusFilter.all);
    expect(c.dbPath, 'D:\\x.db');
    expect(c.startMaximized, isTrue);
    expect(
      (c.windowX, c.windowY, c.windowWidth, c.windowHeight),
      (10, -20, 900, 600),
    );
  });

  test('不正な値は既定値に戻して理由を残す', () {
    File('${dir.path}/settings.ini').writeAsStringSync('[list]\nsort=zzz\n');
    final c = loadConfig(
      registry: FakeRegistryReader({'Theme': 'blue', 'AccentColor': 'red'}),
      baseDir: dir.path,
    );
    expect(c.themeMode, ThemeMode.system);
    expect(c.sort, SortKey.due);
    expect(c.problems.length, 3);
  });

  test('[window] の不正な値は既定値に戻して理由を残す', () {
    File('${dir.path}/settings.ini').writeAsStringSync(
      '[window]\nx=abc\nwidth=50\nheight=700\nmaximized=yes\n',
    );
    final c = loadConfig(registry: FakeRegistryReader(), baseDir: dir.path);
    expect(
      (c.windowX, c.windowY, c.windowWidth, c.windowHeight),
      (0, 0, 1280, 700),
    );
    expect(c.startMaximized, isFalse);
    expect(c.problems.length, 3);
    expect(c.iniEntries.where((e) => e.problem != null).length, 3);
  });

  test('[font] を読む', () {
    File('${dir.path}/settings.ini')
        .writeAsStringSync('[font]\nfamily=Meiryo UI\nsize=20\n');
    final c = loadConfig(registry: FakeRegistryReader(), baseDir: dir.path);
    expect((c.fontFamily, c.fontSize), ('Meiryo UI', 20));
    expect(c.problems, isEmpty);
  });

  test('[font] の不正な値は既定値に戻して理由を残す', () {
    for (final size in ['7', '33', 'abc', '12.5']) {
      File('${dir.path}/settings.ini')
          .writeAsStringSync('[font]\nfamily=\nsize=$size\n');
      final c = loadConfig(registry: FakeRegistryReader(), baseDir: dir.path);
      expect((c.fontFamily, c.fontSize), ('Yu Gothic UI', 13), reason: size);
      expect(c.problems.length, 1, reason: size);
      expect(c.iniEntries.where((e) => e.problem != null).length, 1);
    }
  });

  test('footer.csv を読み、不正な行は捨てて理由を残す', () {
    File('${dir.path}/footer.csv').writeAsStringSync(
      '\uFEFFscreen,row,slot,button,key\r\n'
      'list,1,2,編集,F2\r\n'
      'list,2,2,削除,shift+f3\r\n'
      'list,1,2,検索,F4\r\n' // (row,slot) 重なり
      'list,2,4,新規,Shift+F3\r\n' // key 重なり
      'list,1,13,設定,F5\r\n' // slot 範囲外
      'list,3,1,設定,F5\r\n' // row 範囲外
      'list,1,5,設定,F13\r\n' // key 範囲外
      'list,1,5,登録,F5\r\n' // この画面にないボタン
      'foo,1,1,戻る,F1\r\n' // 知らない screen
      'edit,1,8,取消,f8\r\n',
    );
    final c = loadConfig(registry: FakeRegistryReader(), baseDir: dir.path);
    expect(c.footer.of(FooterScreen.list).map((b) => b.toString()), [
      '1,2,編集,F2',
      '2,2,削除,Shift+F3',
    ]);
    expect(c.footer.of(FooterScreen.list).last.keyLabel, '⇧F3');
    expect(c.footer.of(FooterScreen.edit).single.toString(), '1,8,取消,F8');
    expect(c.footer.usedDefault[FooterScreen.list], isFalse);
    // 1 行も残らない画面は既定の内容
    expect(c.footer.usedDefault[FooterScreen.newTask], isTrue);
    expect(c.footer.usedDefault[FooterScreen.settings], isTrue);
    expect(c.footer.of(FooterScreen.newTask).map((b) => b.toString()), [
      '1,1,登録,F9',
      '1,2,取消,F2',
    ]);
    // 捨てた 7 行 + 既定に戻った 2 画面
    expect(c.problems.length, 9);
    expect(c.problems.any((m) => m.contains('row 1 の slot 2 が重なっている')), isTrue);
    expect(c.problems.any((m) => m.contains('既定の内容を使います')), isTrue);
  });

  test('footer.csv のヘッダーが違う・空なら全画面が既定の内容', () {
    File('${dir.path}/footer.csv')
        .writeAsStringSync('screen,slot,button,key\r\nlist,1,新規,F1\r\n');
    final c = loadConfig(registry: FakeRegistryReader(), baseDir: dir.path);
    expect(c.footer.usedDefault.values.every((v) => v), isTrue);
    expect(c.problems.length, 1);
    expect(c.footer.of(FooterScreen.list).length, 5);
  });

  test('既定のフッター：段・スロット・キーが画面によって違う', () {
    final f = FooterConfig.defaults();
    FooterBinding of(FooterScreen s, String b) =>
        f.of(s).firstWhere((x) => x.button == b);
    // 同じ名前のボタンが、画面によって違う段・スロット
    expect(
      (of(FooterScreen.list, '削除').row, of(FooterScreen.list, '削除').slot),
      (1, 3),
    );
    expect(
      (of(FooterScreen.edit, '削除').row, of(FooterScreen.edit, '削除').slot),
      (2, 5),
    );
    expect(
      of(FooterScreen.newTask, '取消').slot != of(FooterScreen.edit, '取消').slot,
      isTrue,
    );
    // 同じキーに、画面によって違うボタン
    FooterBinding at(FooterScreen s, int key) =>
        f.of(s).firstWhere((x) => x.key == key && !x.shift);
    expect(at(FooterScreen.list, 2).button, '編集');
    expect(at(FooterScreen.newTask, 2).button, '取消');
    // スロットとキーの番号が違う
    expect(
      f.of(FooterScreen.newTask).any((b) => b.slot == 1 && b.key == 9),
      isTrue,
    );
    // Shift つきのキーと 2 段目
    expect(of(FooterScreen.list, '検索').shift, isTrue);
    expect(of(FooterScreen.list, '検索').row, 2);
  });

  test('フッターの位置：段ごとの中心 y', () {
    final a = footerSlotCenter(1, 1, 1200, 800);
    expect((a.x, a.y), (50.0, 728.0));
    final b = footerSlotCenter(2, 12, 1264, 761);
    expect(b.x, closeTo(11.5 * 1264 / 12, 1e-9));
    expect(b.y, 737.0);
    expect(footerSlotCenter(1, 12, 1264, 761).y, 689.0);
  });
}
