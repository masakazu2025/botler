import 'csv_parser.dart';

/// フッターを持つ画面。csv の screen 列の名前は [csvName]。
enum FooterScreen {
  list('list', '一覧', ['新規', '編集', '削除', '検索', '設定']),
  newTask('new', '新規', ['登録', '取消']),
  edit('edit', '編集', ['更新', '削除', '取消']),
  settings('settings', '設定を見る', ['戻る']);

  const FooterScreen(this.csvName, this.label, this.buttons);
  final String csvName;
  final String label;

  /// この画面で割り当てられるボタン名。
  final List<String> buttons;

  static FooterScreen? fromCsvName(String s) {
    for (final v in FooterScreen.values) {
      if (v.csvName == s) return v;
    }
    return null;
  }
}

const footerSlotCount = 12;
const footerRowCount = 2;

/// 1 段の高さ。フッター全体の高さは footerRowHeight × 2。
const footerRowHeight = 48.0;
const footerHeight = footerRowHeight * footerRowCount;

/// 1 行分の割り当て。row は 1〜2、slot は 1〜12、key は 1〜12（F1〜F12）、shift は Shift つきか。
class FooterBinding {
  const FooterBinding(
    this.row,
    this.slot,
    this.button,
    this.key, [
    this.shift = false,
  ]);
  final int row;
  final int slot;
  final String button;
  final int key;
  final bool shift;

  String get keyLabel => shift ? '⇧F$key' : 'F$key';

  /// csv に書く形（F3 / Shift+F3）。
  String get keyCsv => shift ? 'Shift+F$key' : 'F$key';

  @override
  String toString() => '$row,$slot,$button,$keyCsv';
}

const defaultFooterCsv =
    'screen,row,slot,button,key\r\n'
    'list,1,1,新規,F1\r\n'
    'list,1,2,編集,F2\r\n'
    'list,1,3,削除,F3\r\n'
    'list,2,1,検索,Shift+F5\r\n'
    'list,2,12,設定,Shift+F12\r\n'
    'new,1,1,登録,F9\r\n'
    'new,1,2,取消,F2\r\n'
    'edit,1,1,更新,F1\r\n'
    'edit,1,8,取消,F8\r\n'
    'edit,2,5,削除,F4\r\n'
    'settings,1,12,戻る,F12\r\n';

/// 画面ごとの割り当て。
class FooterConfig {
  FooterConfig(this.bindings, this.usedDefault);
  final Map<FooterScreen, List<FooterBinding>> bindings;

  /// その画面が既定の内容を使っているか。
  final Map<FooterScreen, bool> usedDefault;

  List<FooterBinding> of(FooterScreen s) => bindings[s] ?? const [];

  /// 既定の内容だけの設定。
  static FooterConfig defaults() => parseFooter(defaultFooterCsv).config;
}

class FooterLoadResult {
  FooterLoadResult(this.config, this.problems);
  final FooterConfig config;
  final List<String> problems;
}

/// 段 row（1 か 2）・スロット slot（1 始まり）の中心の位置。
/// 中身の領域（幅 [width]・高さ [height]）の中での座標。
/// x = (slot - 0.5) × width / 12
/// y = height - footerRowHeight × (2 - row) - footerRowHeight / 2
({double x, double y}) footerSlotCenter(
  int row,
  int slot,
  double width,
  double height,
) => (
  x: (slot - 0.5) * width / footerSlotCount,
  y: height - footerRowHeight * (footerRowCount - row) - footerRowHeight / 2,
);

/// "F1"〜"F12" と "Shift+F1"〜"Shift+F12" を (番号, Shift か) に直す。違えば null。
({int key, bool shift})? parseFunctionKey(String s) {
  final m = RegExp(
    r'^(shift\+)?f(\d{1,2})$',
    caseSensitive: false,
  ).firstMatch(s.trim());
  if (m == null) return null;
  final n = int.parse(m.group(2)!);
  if (n < 1 || n > 12) return null;
  return (key: n, shift: m.group(1) != null);
}

/// footer.csv の中身を読む。不正な行は捨て、理由を problems に入れる。
/// 画面ごとに 1 行も残らなければ、その画面は既定の内容を使う。
FooterLoadResult parseFooter(String text) {
  final problems = <String>[];
  final result = <FooterScreen, List<FooterBinding>>{
    for (final s in FooterScreen.values) s: <FooterBinding>[],
  };
  final rows = parseCsv(text);
  var headerOk = true;
  if (rows.isEmpty) {
    problems.add('footer.csv：中身がありません');
    headerOk = false;
  } else {
    final h = rows.first.map((e) => e.trim().toLowerCase()).toList();
    if (h.length < 5 ||
        h[0] != 'screen' ||
        h[1] != 'row' ||
        h[2] != 'slot' ||
        h[3] != 'button' ||
        h[4] != 'key') {
      problems.add('footer.csv：ヘッダーが screen,row,slot,button,key ではありません');
      headerOk = false;
    }
  }
  if (headerOk) {
    for (var i = 1; i < rows.length; i++) {
      final r = rows[i];
      final line = i + 1;
      String bad(String why) => 'footer.csv $line 行目：$why ので捨てました';
      if (r.length < 5) {
        problems.add(bad('列が足りない'));
        continue;
      }
      final screenRaw = r[0].trim();
      final screen = FooterScreen.fromCsvName(screenRaw);
      if (screen == null) {
        problems.add(
          bad('screen「$screenRaw」は list / new / edit / settings ではない'),
        );
        continue;
      }
      final rowRaw = r[1].trim();
      final row = RegExp(r'^\d+$').hasMatch(rowRaw)
          ? int.tryParse(rowRaw)
          : null;
      if (row == null || row < 1 || row > footerRowCount) {
        problems.add(bad('row「$rowRaw」は 1 か 2 ではない'));
        continue;
      }
      final slotRaw = r[2].trim();
      final slot = RegExp(r'^\d+$').hasMatch(slotRaw)
          ? int.tryParse(slotRaw)
          : null;
      if (slot == null || slot < 1 || slot > footerSlotCount) {
        problems.add(bad('slot「$slotRaw」は 1〜12 ではない'));
        continue;
      }
      final button = r[3].trim();
      if (!screen.buttons.contains(button)) {
        problems.add(
          bad(
            '${screen.csvName} 画面に button「$button」はない'
            '（${screen.buttons.join(' / ')}）',
          ),
        );
        continue;
      }
      final keyRaw = r[4].trim();
      final key = parseFunctionKey(keyRaw);
      if (key == null) {
        problems.add(bad('key「$keyRaw」は F1〜F12 / Shift+F1〜Shift+F12 ではない'));
        continue;
      }
      final list = result[screen]!;
      if (list.any((b) => b.row == row && b.slot == slot)) {
        problems.add(
          bad('${screen.csvName} 画面で row $row の slot $slot が重なっている'),
        );
        continue;
      }
      if (list.any((b) => b.key == key.key && b.shift == key.shift)) {
        problems.add(bad('${screen.csvName} 画面で key「$keyRaw」が重なっている'));
        continue;
      }
      if (list.any((b) => b.button == button)) {
        problems.add(bad('${screen.csvName} 画面で button「$button」が重なっている'));
        continue;
      }
      list.add(FooterBinding(row, slot, button, key.key, key.shift));
    }
  }
  final used = <FooterScreen, bool>{};
  for (final s in FooterScreen.values) {
    if (result[s]!.isEmpty) {
      result[s] = List.of(_defaultBindings[s]!);
      used[s] = true;
      if (headerOk) {
        problems.add('footer.csv：${s.csvName} 画面に使える行が 1 行もないので既定の内容を使います');
      }
    } else {
      used[s] = false;
      result[s]!.sort(
        (a, b) =>
            a.row != b.row ? a.row.compareTo(b.row) : a.slot.compareTo(b.slot),
      );
    }
  }
  return FooterLoadResult(FooterConfig(result, used), problems);
}

/// 既定の内容（defaultFooterCsv をそのまま読んだもの）。
final Map<FooterScreen, List<FooterBinding>> _defaultBindings = () {
  final m = <FooterScreen, List<FooterBinding>>{
    for (final s in FooterScreen.values) s: <FooterBinding>[],
  };
  final rows = parseCsv(defaultFooterCsv);
  for (final r in rows.skip(1)) {
    final k = parseFunctionKey(r[4])!;
    m[FooterScreen.fromCsvName(r[0])!]!.add(
      FooterBinding(int.parse(r[1]), int.parse(r[2]), r[3], k.key, k.shift),
    );
  }
  return m;
}();
