import 'dart:io';

import 'package:botler_mockapp/db/task_repository.dart';
import 'package:botler_mockapp/main.dart';
import 'package:botler_mockapp/models/task.dart';
import 'package:botler_mockapp/settings/app_config.dart';
import 'package:botler_mockapp/settings/footer.dart';
import 'package:botler_mockapp/settings/registry_reader.dart';
import 'package:botler_mockapp/ui/settings_page.dart';
import 'package:botler_mockapp/ui/task_controller.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:path/path.dart' as p;

Task t(
  String title, {
  String? cat,
  String? due,
  int count = 0,
  bool done = false,
  String memo = '',
}) {
  final now = DateTime(2026, 1, 1);
  return Task(
    title: title,
    categoryId: cat,
    due: due,
    count: count,
    done: done,
    memo: memo,
    created: now,
    updated: now,
  );
}

late Directory tmp;
late TaskController controller;
late AppConfig config;

Future<void> boot(
  WidgetTester tester,
  List<Task> tasks, {
  StatusFilter status = StatusFilter.all,
  String? footerCsv,
}) async {
  tester.view.physicalSize = const Size(1200, 800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  tmp = Directory.systemTemp.createTempSync('mockapp_w');
  addTearDown(() => tmp.deleteSync(recursive: true));
  final base = p.join(tmp.path, 'a');
  if (footerCsv != null) {
    Directory(base).createSync(recursive: true);
    File(p.join(base, 'footer.csv')).writeAsStringSync(footerCsv);
  }
  config = loadConfig(registry: FakeRegistryReader(), baseDir: base);
  controller = TaskController(
    repo: InMemoryTaskRepository(tasks),
    categories: config.categories,
    status: status,
  );
  await tester.pumpWidget(MockApp(config: config, controller: controller));
  await tester.pump();
}

void main() {
  testWidgets('一覧：件数が多くてもスクロールで最後まで見える', (tester) async {
    await boot(tester, [
      for (var i = 1; i <= 100; i++) t('タスク$i', due: '2099-01-01'),
    ]);
    expect(find.text('タスク1'), findsOneWidget);
    expect(find.text('タスク100'), findsNothing);
    await tester.drag(find.byType(ListView), const Offset(0, -10000));
    await tester.pump();
    expect(find.text('タスク100'), findsOneWidget);
  });

  testWidgets('一覧：カテゴリのチップ・不明カテゴリ・期日切れ', (tester) async {
    await boot(tester, [
      t('A', cat: 'work', due: '2099-01-01'),
      t('B', cat: 'gone', due: '2000-01-01'),
    ]);
    expect(find.text('仕事'), findsOneWidget);
    expect(find.text('（不明なカテゴリ）'), findsOneWidget);
    expect(find.byIcon(Icons.error_outline), findsOneWidget); // 期日切れは B だけ
  });

  testWidgets('絞り込み：検索・状態・カテゴリ', (tester) async {
    await boot(tester, [
      t('牛乳を買う', cat: 'shopping', memo: '2 本'),
      t('資料を書く', cat: 'work', done: true),
      t('掃除', cat: 'home', memo: '資料の山'),
    ]);
    await tester.enterText(find.byType(TextField).first, '資料');
    await tester.pump();
    expect(find.text('資料を書く'), findsOneWidget);
    expect(find.text('掃除'), findsOneWidget);
    expect(find.text('牛乳を買う'), findsNothing);

    await tester.tap(find.text('未完了'));
    await tester.pump();
    expect(find.text('資料を書く'), findsNothing);
    expect(find.text('掃除'), findsOneWidget);

    controller.status = StatusFilter.all;
    controller.query = '';
    controller.categoryId = 'work';
    await tester.pump();
    expect(find.text('資料を書く'), findsOneWidget);
    expect(find.text('牛乳を買う'), findsNothing);
  });

  testWidgets('完了チェックをその場で切り替える', (tester) async {
    await boot(tester, [t('A')]);
    await tester.tap(find.byType(Checkbox));
    await tester.pump();
    expect(controller.visible.first.done, isTrue);
  });

  testWidgets('編集：新規作成と入力エラー', (tester) async {
    await boot(tester, []);
    await tester.tap(find.text('F1 新規'));
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsOneWidget);

    await tester.tap(find.text('F9 登録'));
    await tester.pump();
    expect(find.text('タイトルを入力してください'), findsOneWidget);
    expect(controller.totalCount, 0);

    final fields = find.byType(TextFormField);
    await tester.enterText(fields.at(0), '新しいタスク');
    await tester.enterText(fields.at(3), 'abc');
    await tester.tap(find.text('F9 登録'));
    await tester.pump();
    expect(find.text('0 以上の整数を入力してください'), findsOneWidget);
    await tester.enterText(fields.at(2), '2026-13-40');
    await tester.tap(find.text('F9 登録'));
    await tester.pump();
    expect(find.text('YYYY-MM-DD の形で入力してください'), findsOneWidget);

    await tester.enterText(fields.at(2), '2026-05-06');
    await tester.enterText(fields.at(3), '12');
    await tester.tap(find.text('F9 登録'));
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsNothing);
    expect(controller.totalCount, 1);
    final saved = controller.visible.first;
    expect(saved.title, '新しいタスク');
    expect(saved.due, '2026-05-06');
    expect(saved.count, 12);
  });

  testWidgets('編集：行クリックで開き、変更を保存する', (tester) async {
    await boot(tester, [t('元のタイトル', count: 3)]);
    await tester.tap(find.text('元のタイトル'));
    await tester.pumpAndSettle();
    expect(find.text('タスクを編集'), findsOneWidget);
    await tester.enterText(find.byType(TextFormField).first, '変えた');
    await tester.sendKeyDownEvent(LogicalKeyboardKey.control);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyS); // Ctrl+S で保存
    await tester.sendKeyUpEvent(LogicalKeyboardKey.control);
    await tester.pumpAndSettle();
    expect(find.text('タスクを編集'), findsNothing);
    expect(controller.visible.single.title, '変えた');
  });

  testWidgets('編集：Esc で閉じる（保存しない）', (tester) async {
    await boot(tester, [t('A')]);
    await tester.tap(find.text('A'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField).first, 'B');
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('タスクを編集'), findsNothing);
    expect(controller.visible.single.title, 'A');
  });

  testWidgets('編集：削除は確認ダイアログを出す', (tester) async {
    await boot(tester, [t('消す')]);
    await tester.tap(find.text('消す'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('F4 削除'));
    await tester.pumpAndSettle();
    expect(find.text('タスクを削除'), findsOneWidget);
    await tester.tap(find.text('キャンセル').last);
    await tester.pumpAndSettle();
    expect(controller.totalCount, 1);
    await tester.tap(find.text('F4 削除'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '削除'));
    await tester.pumpAndSettle();
    expect(controller.totalCount, 0);
    expect(find.text('タスクを編集'), findsNothing);
  });

  testWidgets('ショートカット：F1 で新規、矢印で選び Enter で編集、Delete で削除', (tester) async {
    await boot(tester, [t('一つ目'), t('二つ目')]);
    await tester.sendKeyEvent(LogicalKeyboardKey.f1);
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();

    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(find.text('タスクを編集'), findsOneWidget);
    expect(find.widgetWithText(TextFormField, '二つ目'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();

    await tester.sendKeyEvent(LogicalKeyboardKey.delete);
    await tester.pumpAndSettle();
    expect(find.text('タスクを削除'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, '削除'));
    await tester.pumpAndSettle();
    expect(controller.visible.map((e) => e.title), ['一つ目']);
  });

  testWidgets('ショートカット：Ctrl+F で検索欄へ', (tester) async {
    await boot(tester, [t('A')]);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.control);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyF);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.control);
    await tester.pump();
    final editable = tester.state<EditableTextState>(
      find.byType(EditableText).first,
    );
    expect(editable.widget.focusNode.hasFocus, isTrue);
  });

  testWidgets('設定を見る画面に読んだ値と既定値が出る', (tester) async {
    await boot(tester, []);
    await tester.tap(find.text('⇧F12 設定'));
    await tester.pumpAndSettle();
    final settingsScroll = find
        .descendant(
          of: find.byType(SettingsPage),
          matching: find.byType(Scrollable),
        )
        .first;
    expect(find.text('Theme'), findsOneWidget);
    expect(find.text('既定値を使用'), findsWidgets);
    expect(find.textContaining('settings.ini'), findsWidgets);
    await tester.scrollUntilVisible(
      find.text('仕事'),
      300,
      scrollable: settingsScroll,
    );
    expect(find.text('仕事'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.text('1280 × 800'),
      300,
      scrollable: settingsScroll,
    );
    expect(find.text('1280 × 800'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.textContaining('2段目 スロット12：⇧F12 設定'),
      300,
      scrollable: settingsScroll,
    );
    expect(find.text('footer.csv（フッターのボタン）'), findsOneWidget);
    expect(find.textContaining('2段目 スロット12：⇧F12 設定'), findsOneWidget);
  });

  testWidgets('フッター：画面ごとに切り替わり、スロットの中心は式どおり', (tester) async {
    await boot(tester, [t('A')]);
    void at(String text, int row, int slot) {
      final c = footerSlotCenter(row, slot, 1200, 800);
      final o = tester.getCenter(find.text(text));
      expect(o.dx, closeTo(c.x, 0.5), reason: text);
      expect(o.dy, closeTo(c.y, 0.5), reason: text);
    }

    // 一覧：新規・編集・削除は 1 段目、検索・設定は 2 段目（Shift つき）
    for (final s in ['F1 新規', 'F2 編集', 'F3 削除', '⇧F5 検索', '⇧F12 設定']) {
      expect(find.text(s), findsOneWidget, reason: s);
    }
    expect(find.text('F9 登録'), findsNothing);
    at('F2 編集', 1, 2);
    at('F3 削除', 1, 3);
    at('⇧F5 検索', 2, 1);
    at('⇧F12 設定', 2, 12);
    expect(footerSlotCenter(1, 2, 1200, 800).x, 150);
    expect(footerSlotCenter(1, 2, 1200, 800).y, 728);
    expect(footerSlotCenter(2, 2, 1200, 800).y, 776);

    // 新規：スロット 1 は F9 の登録、取消は F2
    await tester.tap(find.text('F1 新規'));
    await tester.pumpAndSettle();
    expect(find.text('F2 取消'), findsOneWidget);
    expect(find.text('F2 編集'), findsNothing);
    at('F9 登録', 1, 1);
    at('F2 取消', 1, 2);
    await tester.tap(find.text('F2 取消'));
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsNothing);

    // 編集：削除は 2 段目のスロット 5（一覧では 1 段目のスロット 3）
    await tester.tap(find.text('A'));
    await tester.pumpAndSettle();
    expect(find.text('F1 更新'), findsOneWidget);
    at('F4 削除', 2, 5);
    at('F8 取消', 1, 8);
  });

  testWidgets('フッター：ファンクションキーはその画面の割り当てで働く', (tester) async {
    await boot(tester, [t('A'), t('B')]);
    Future<void> press(LogicalKeyboardKey k, {bool shift = false}) async {
      if (shift) await tester.sendKeyDownEvent(LogicalKeyboardKey.shift);
      await tester.sendKeyEvent(k);
      if (shift) await tester.sendKeyUpEvent(LogicalKeyboardKey.shift);
      await tester.pumpAndSettle();
    }

    // F2 は一覧では編集（選んでいなければ何もしない）
    await press(LogicalKeyboardKey.f2);
    expect(find.text('タスクを編集'), findsNothing);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await press(LogicalKeyboardKey.f2);
    expect(find.text('タスクを編集'), findsOneWidget);
    // 割り当てのないキー（F7）は何もしない
    await press(LogicalKeyboardKey.f7);
    expect(find.text('タスクを編集'), findsOneWidget);
    // 編集では F8 が取消
    await press(LogicalKeyboardKey.f8);
    expect(find.text('タスクを編集'), findsNothing);
    // 新規では F2 は取消
    await press(LogicalKeyboardKey.f1);
    expect(find.text('新規タスク'), findsOneWidget);
    await press(LogicalKeyboardKey.f2);
    expect(find.text('新規タスク'), findsNothing);
    // 一覧：F5（Shift なし）は割り当てなし、Shift+F5 で検索欄へ
    final editable = tester.state<EditableTextState>(
      find.byType(EditableText).first,
    );
    await press(LogicalKeyboardKey.f5);
    expect(editable.widget.focusNode.hasFocus, isFalse);
    await press(LogicalKeyboardKey.f5, shift: true);
    expect(editable.widget.focusNode.hasFocus, isTrue);
    // 設定を見る：Shift+F12 で開き、F12 で戻る
    await press(LogicalKeyboardKey.f12, shift: true);
    expect(find.text('設定を見る'), findsOneWidget);
    await press(LogicalKeyboardKey.f12);
    expect(find.text('設定を見る'), findsNothing);
  });

  testWidgets('フッター：一覧の削除キーで確認つきに削除する', (tester) async {
    await boot(tester, [t('消す')]);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.sendKeyEvent(LogicalKeyboardKey.f3);
    await tester.pumpAndSettle();
    expect(find.text('タスクを削除'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, '削除'));
    await tester.pumpAndSettle();
    expect(controller.totalCount, 0);
  });

  testWidgets('フッター：footer.csv の割り当てが画面に反映される', (tester) async {
    await boot(
      tester,
      [t('A')],
      footerCsv:
          'screen,row,slot,button,key\n'
          'list,2,12,新規,F6\n'
          'list,1,1,編集,F9\n'
          'list,1,3,でたらめ,F1\n',
    );
    expect(find.text('F6 新規'), findsOneWidget);
    expect(find.text('F9 編集'), findsOneWidget);
    expect(find.text('F3 削除'), findsNothing);
    final c = footerSlotCenter(2, 12, 1200, 800);
    final o = tester.getCenter(find.text('F6 新規'));
    expect(o.dx, closeTo(c.x, 0.5));
    expect(o.dy, closeTo(c.y, 0.5));
    await tester.sendKeyEvent(LogicalKeyboardKey.f6);
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsOneWidget);
    expect(find.text('F9 登録'), findsOneWidget); // new 画面は既定に戻っている
  });

  test('SQLite のリポジトリ（メモリ上）で保存・更新・削除できる', () {
    final r = SqliteTaskRepository.open(':memory:');
    final saved = r.save(t('A', cat: 'work', due: '2026-01-02', count: 2));
    expect(saved.id, isNotNull);
    r.save(saved.copyWith(title: 'B'));
    r.setDone(saved.id!, true);
    final all = r.all();
    expect(all.single.title, 'B');
    expect(all.single.done, isTrue);
    expect(all.single.categoryId, 'work');
    r.delete(saved.id!);
    expect(r.all(), isEmpty);
  });
}
