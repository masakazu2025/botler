import 'dart:convert';
import 'dart:io';

import 'package:material_ui/material_ui.dart' show Color, ThemeMode;
import 'package:path/path.dart' as p;

import '../models/category.dart';
import 'categories.dart';
import 'footer.dart';
import 'ini_parser.dart';
import 'registry_reader.dart';

enum SortKey { due, created, title }

enum StatusFilter { all, open, done }

const defaultAccent = '#22B8CF';
const defaultWindowTitle = 'botler もどき';

const defaultSettingsIni = '''[list]
sort=due             ; due / created / title
order=asc            ; asc / desc
default_status=open  ; all / open / done

[database]
path=                ; 空なら tasks.db（このフォルダー）

[window]
x=0                  ; ウィンドウ全体の左上の位置（ピクセル）
y=0
width=1280           ; ウィンドウ全体の大きさ（ピクセル、200 以上）
height=800
maximized=false      ; true なら最大化して起動する（true / false）

[font]
family=Yu Gothic UI  ; 画面全体とフッターの書体（空なら Yu Gothic UI）
size=13              ; フッターの文字の大きさ（8〜32 の整数）
''';

const defaultWindowX = 0;
const defaultWindowY = 0;
const defaultWindowWidth = 1280;
const defaultWindowHeight = 800;
const minWindowSize = 200;

const defaultFontFamily = 'Yu Gothic UI';
const defaultFontSize = 13;
const minFontSize = 8;
const maxFontSize = 32;

/// 設定 1 項目を、どこから読んだかと一緒に持つ（設定画面に出す）。
class SettingEntry {
  const SettingEntry(this.name, this.value, this.source, {this.problem});
  final String name;
  final String value;

  /// 「レジストリ」「ini」「既定値」など。
  final String source;
  final String? problem;
}

class AppConfig {
  AppConfig({
    required this.baseDir,
    required this.themeMode,
    required this.accent,
    required this.windowTitle,
    required this.sort,
    required this.ascending,
    required this.defaultStatus,
    required this.dbPath,
    this.startMaximized = false,
    this.windowX = defaultWindowX,
    this.windowY = defaultWindowY,
    this.windowWidth = defaultWindowWidth,
    this.windowHeight = defaultWindowHeight,
    this.fontFamily = defaultFontFamily,
    this.fontSize = defaultFontSize,
    required this.iniPath,
    required this.csvPath,
    required this.footerPath,
    required this.footer,
    required this.categories,
    required this.registryEntries,
    required this.iniEntries,
    required this.problems,
    this.iniExisted = true,
    this.csvExisted = true,
    this.footerExisted = true,
  });

  final String baseDir;
  final ThemeMode themeMode;
  final Color accent;
  final String windowTitle;
  final SortKey sort;
  final bool ascending;
  final StatusFilter defaultStatus;
  final String dbPath;
  final bool startMaximized;
  final int windowX;
  final int windowY;
  final int windowWidth;
  final int windowHeight;
  final String fontFamily;
  final int fontSize;
  final String iniPath;
  final String csvPath;
  final String footerPath;
  final FooterConfig footer;
  final List<Category> categories;
  final List<SettingEntry> registryEntries;
  final List<SettingEntry> iniEntries;
  final List<String> problems;
  final bool iniExisted;
  final bool csvExisted;
  final bool footerExisted;

  /// DB を開けなかったときなどに画面へ出す問題を足す。
  AppConfig withProblem(String message) => AppConfig(
    baseDir: baseDir,
    themeMode: themeMode,
    accent: accent,
    windowTitle: windowTitle,
    sort: sort,
    ascending: ascending,
    defaultStatus: defaultStatus,
    dbPath: dbPath,
    startMaximized: startMaximized,
    windowX: windowX,
    windowY: windowY,
    windowWidth: windowWidth,
    windowHeight: windowHeight,
    fontFamily: fontFamily,
    fontSize: fontSize,
    iniPath: iniPath,
    csvPath: csvPath,
    footerPath: footerPath,
    footer: footer,
    categories: categories,
    registryEntries: registryEntries,
    iniEntries: iniEntries,
    problems: [...problems, message],
    iniExisted: iniExisted,
    csvExisted: csvExisted,
    footerExisted: footerExisted,
  );
}

String defaultBaseDir() {
  final local = Platform.environment['LOCALAPPDATA'];
  final root = (local != null && local.isNotEmpty)
      ? local
      : Directory.systemTemp.path;
  return p.join(root, 'botler', 'mockapp');
}

String _readText(File f) {
  var s = utf8.decode(f.readAsBytesSync(), allowMalformed: true);
  if (s.startsWith('﻿')) s = s.substring(1);
  return s;
}

/// レジストリ・ini・csv を読んで設定を作る。値が不正なら既定値に戻し、落ちない。
/// ファイルがなければ既定の内容で作る（[createDefaults]）。レジストリには書かない。
AppConfig loadConfig({
  required RegistryReader registry,
  String? baseDir,
  bool createDefaults = true,
}) {
  final dir = baseDir ?? defaultBaseDir();
  final problems = <String>[];
  final iniPath = p.join(dir, 'settings.ini');
  final csvPath = p.join(dir, 'categories.csv');
  final footerPath = p.join(dir, 'footer.csv');

  // ---- レジストリ ----
  final regEntries = <SettingEntry>[];
  String? regValue(String name) {
    try {
      final v = registry.read(name);
      return (v == null || v.trim().isEmpty) ? null : v.trim();
    } catch (_) {
      return null;
    }
  }

  var themeMode = ThemeMode.system;
  final themeRaw = regValue('Theme');
  if (themeRaw == null) {
    regEntries.add(const SettingEntry('Theme', 'system', '既定値'));
  } else {
    final t = {
      'light': ThemeMode.light,
      'dark': ThemeMode.dark,
      'system': ThemeMode.system,
    }[themeRaw.toLowerCase()];
    if (t == null) {
      final msg =
          'レジストリ Theme「$themeRaw」は light / dark / system ではないので system にしました';
      problems.add(msg);
      regEntries.add(SettingEntry('Theme', 'system', '既定値', problem: msg));
    } else {
      themeMode = t;
      regEntries.add(SettingEntry('Theme', themeRaw, 'レジストリ'));
    }
  }

  var accent = parseHexColor(defaultAccent)!;
  final accentRaw = regValue('AccentColor');
  if (accentRaw == null) {
    regEntries.add(const SettingEntry('AccentColor', defaultAccent, '既定値'));
  } else {
    final c = parseHexColor(accentRaw);
    if (c == null) {
      final msg =
          'レジストリ AccentColor「$accentRaw」は #RRGGBB ではないので $defaultAccent にしました';
      problems.add(msg);
      regEntries.add(
        SettingEntry('AccentColor', defaultAccent, '既定値', problem: msg),
      );
    } else {
      accent = c;
      regEntries.add(SettingEntry('AccentColor', accentRaw, 'レジストリ'));
    }
  }

  var windowTitle = defaultWindowTitle;
  final titleRaw = registry.read('WindowTitle');
  if (titleRaw == null || titleRaw.trim().isEmpty) {
    regEntries.add(
      const SettingEntry('WindowTitle', defaultWindowTitle, '既定値'),
    );
  } else {
    windowTitle = titleRaw;
    regEntries.add(SettingEntry('WindowTitle', titleRaw, 'レジストリ'));
  }

  // ---- ファイルの用意 ----
  var iniExisted = File(iniPath).existsSync();
  var csvExisted = File(csvPath).existsSync();
  var footerExisted = File(footerPath).existsSync();
  if (createDefaults) {
    try {
      Directory(dir).createSync(recursive: true);
      if (!iniExisted) File(iniPath).writeAsStringSync(defaultSettingsIni);
      if (!csvExisted) File(csvPath).writeAsStringSync(defaultCategoriesCsv);
      if (!footerExisted) {
        File(footerPath).writeAsStringSync(defaultFooterCsv);
      }
    } catch (e) {
      problems.add('既定のファイルを作れませんでした：$e');
    }
  }

  // ---- ini ----
  var sort = SortKey.due;
  var ascending = true;
  var status = StatusFilter.open;
  var dbPath = p.join(dir, 'tasks.db');
  final iniEntries = <SettingEntry>[];
  Map<String, Map<String, String>> ini = {};
  final iniFile = File(iniPath);
  if (iniFile.existsSync()) {
    try {
      ini = parseIni(_readText(iniFile));
    } catch (e) {
      problems.add('settings.ini を読めませんでした（既定値を使います）：$e');
    }
  } else {
    problems.add('settings.ini がありません（既定値を使います）');
  }

  T pick<T>(
    String section,
    String key,
    Map<String, T> choices,
    T def,
    String defText,
    void Function(T) set,
  ) {
    final raw = ini[section]?[key];
    final name = '[$section] $key';
    if (raw == null || raw.isEmpty) {
      iniEntries.add(SettingEntry(name, defText, '既定値'));
      return def;
    }
    final v = choices[raw.toLowerCase()];
    if (v == null) {
      final msg =
          'settings.ini $name「$raw」は ${choices.keys.join(' / ')} ではないので $defText にしました';
      problems.add(msg);
      iniEntries.add(SettingEntry(name, defText, '既定値', problem: msg));
      return def;
    }
    iniEntries.add(SettingEntry(name, raw, 'ini'));
    set(v);
    return v;
  }

  sort = pick(
    'list',
    'sort',
    {for (final k in SortKey.values) k.name: k},
    SortKey.due,
    'due',
    (_) {},
  );
  final order = pick(
    'list',
    'order',
    {'asc': true, 'desc': false},
    true,
    'asc',
    (_) {},
  );
  ascending = order;
  status = pick(
    'list',
    'default_status',
    {for (final k in StatusFilter.values) k.name: k},
    StatusFilter.open,
    'open',
    (_) {},
  );

  final startMaximized = pick(
    'window',
    'maximized',
    {'true': true, 'false': false},
    false,
    'false',
    (_) {},
  );

  int pickInt(
    String section,
    String key,
    int def,
    bool Function(int) ok,
    String rule,
  ) {
    final raw = ini[section]?[key];
    final name = '[$section] $key';
    if (raw == null || raw.isEmpty) {
      iniEntries.add(SettingEntry(name, '$def', '既定値'));
      return def;
    }
    final v = RegExp(r'^-?\d+$').hasMatch(raw) ? int.tryParse(raw) : null;
    if (v == null || !ok(v)) {
      final msg = 'settings.ini $name「$raw」は$ruleではないので $def にしました';
      problems.add(msg);
      iniEntries.add(SettingEntry(name, '$def', '既定値', problem: msg));
      return def;
    }
    iniEntries.add(SettingEntry(name, raw, 'ini'));
    return v;
  }

  final windowX = pickInt('window', 'x', defaultWindowX, (_) => true, '整数');
  final windowY = pickInt('window', 'y', defaultWindowY, (_) => true, '整数');
  final windowWidth = pickInt(
    'window',
    'width',
    defaultWindowWidth,
    (v) => v >= minWindowSize,
    '$minWindowSize 以上の整数',
  );
  final windowHeight = pickInt(
    'window',
    'height',
    defaultWindowHeight,
    (v) => v >= minWindowSize,
    '$minWindowSize 以上の整数',
  );

  var fontFamily = defaultFontFamily;
  final familyRaw = ini['font']?['family'];
  if (familyRaw == null || familyRaw.isEmpty) {
    iniEntries.add(SettingEntry('[font] family', defaultFontFamily, '既定値'));
  } else {
    fontFamily = familyRaw;
    iniEntries.add(SettingEntry('[font] family', familyRaw, 'ini'));
  }
  final fontSize = pickInt(
    'font',
    'size',
    defaultFontSize,
    (v) => v >= minFontSize && v <= maxFontSize,
    '$minFontSize〜$maxFontSize の整数',
  );

  final dbRaw = ini['database']?['path'];
  if (dbRaw == null || dbRaw.isEmpty) {
    iniEntries.add(SettingEntry('[database] path', dbPath, '既定値'));
  } else {
    dbPath = dbRaw;
    iniEntries.add(SettingEntry('[database] path', dbRaw, 'ini'));
  }

  // ---- csv ----
  var categories = <Category>[];
  final csvFile = File(csvPath);
  if (csvFile.existsSync()) {
    try {
      final r = parseCategories(_readText(csvFile));
      categories = r.categories;
      problems.addAll(r.problems);
    } catch (e) {
      problems.add('categories.csv を読めませんでした：$e');
    }
  } else {
    problems.add('categories.csv がありません（カテゴリなしで動きます）');
  }

  // ---- footer.csv ----
  var footer = FooterConfig.defaults();
  final footerFile = File(footerPath);
  if (footerFile.existsSync()) {
    try {
      final r = parseFooter(_readText(footerFile));
      footer = r.config;
      problems.addAll(r.problems);
    } catch (e) {
      problems.add('footer.csv を読めませんでした（既定の内容を使います）：$e');
    }
  } else {
    problems.add('footer.csv がありません（既定の内容を使います）');
  }

  return AppConfig(
    baseDir: dir,
    themeMode: themeMode,
    accent: accent,
    windowTitle: windowTitle,
    sort: sort,
    ascending: ascending,
    defaultStatus: status,
    dbPath: dbPath,
    startMaximized: startMaximized,
    windowX: windowX,
    windowY: windowY,
    windowWidth: windowWidth,
    windowHeight: windowHeight,
    fontFamily: fontFamily,
    fontSize: fontSize,
    iniPath: iniPath,
    csvPath: csvPath,
    footerPath: footerPath,
    footer: footer,
    categories: categories,
    registryEntries: regEntries,
    iniEntries: iniEntries,
    problems: problems,
    iniExisted: iniExisted,
    csvExisted: csvExisted,
    footerExisted: footerExisted,
  );
}
