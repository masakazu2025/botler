import 'dart:io';

import 'package:botler_mockapp/settings/app_config.dart';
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
    expect(c.startMaximized, isTrue);
    expect(c.categories.length, 4);
    expect(c.problems, isEmpty);
    expect(c.registryEntries.every((e) => e.source == '既定値'), isTrue);
  });

  test('レジストリと ini の値を読む', () {
    File('${dir.path}/settings.ini').writeAsStringSync(
      '[list]\nsort=title\norder=desc\ndefault_status=all\n[database]\npath=D:\\x.db\n[window]\nmaximized=false\n',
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
    expect(c.startMaximized, isFalse);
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
}
