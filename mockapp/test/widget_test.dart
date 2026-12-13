import 'package:botler_mockapp/db/task_repository.dart';
import 'package:botler_mockapp/main.dart';
import 'package:botler_mockapp/models/task.dart';
import 'package:botler_mockapp/settings/app_config.dart';
import 'package:botler_mockapp/settings/registry_reader.dart';
import 'package:botler_mockapp/ui/task_controller.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:path/path.dart' as p;

import 'dart:io';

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

Future<void> boot(
  WidgetTester tester,
  List<Task> tasks, {
  StatusFilter status = StatusFilter.all,
}) async {
  tester.view.physicalSize = const Size(1200, 800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  tmp = Directory.systemTemp.createTempSync('mockapp_w');
  addTearDown(() => tmp.deleteSync(recursive: true));
  final config = loadConfig(
    registry: FakeRegistryReader(),
    baseDir: p.join(tmp.path, 'a'),
  );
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
    await tester.tap(find.text('新規'));
    await tester.pumpAndSettle();
    expect(find.text('新規タスク'), findsOneWidget);

    await tester.tap(find.text('保存'));
    await tester.pump();
    expect(find.text('タイトルを入力してください'), findsOneWidget);
    expect(controller.totalCount, 0);

    final fields = find.byType(TextFormField);
    await tester.enterText(fields.at(0), '新しいタスク');
    await tester.enterText(fields.at(3), 'abc');
    await tester.tap(find.text('保存'));
    await tester.pump();
    expect(find.text('0 以上の整数を入力してください'), findsOneWidget);
    await tester.enterText(fields.at(2), '2026-13-40');
    await tester.tap(find.text('保存'));
    await tester.pump();
    expect(find.text('YYYY-MM-DD の形で入力してください'), findsOneWidget);

    await tester.enterText(fields.at(2), '2026-05-06');
    await tester.enterText(fields.at(3), '12');
    await tester.tap(find.text('保存'));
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
    await tester.tap(find.text('削除'));
    await tester.pumpAndSettle();
    expect(find.text('タスクを削除'), findsOneWidget);
    await tester.tap(find.text('キャンセル').last);
    await tester.pumpAndSettle();
    expect(controller.totalCount, 1);
    await tester.tap(find.text('削除'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '削除'));
    await tester.pumpAndSettle();
    expect(controller.totalCount, 0);
    expect(find.text('タスクを編集'), findsNothing);
  });

  testWidgets('ショートカット：Ctrl+N で新規、矢印で選び Enter で編集、Delete で削除', (tester) async {
    await boot(tester, [t('一つ目'), t('二つ目')]);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.control);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyN);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.control);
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

  testWidgets('ショートカット：Ctrl+F で検索欄へ、ヘルプが開く', (tester) async {
    await boot(tester, [t('A')]);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.control);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyF);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.control);
    await tester.pump();
    final editable = tester.state<EditableTextState>(
      find.byType(EditableText).first,
    );
    expect(editable.widget.focusNode.hasFocus, isTrue);

    await tester.tap(find.byTooltip('ショートカット一覧'));
    await tester.pumpAndSettle();
    expect(find.text('Ctrl+N'), findsOneWidget);
    expect(find.text('Ctrl+S'), findsOneWidget);
  });

  testWidgets('設定を見る画面に読んだ値と既定値が出る', (tester) async {
    await boot(tester, []);
    await tester.tap(find.byTooltip('設定を見る'));
    await tester.pumpAndSettle();
    expect(find.text('Theme'), findsOneWidget);
    expect(find.text('既定値を使用'), findsWidgets);
    expect(find.text('仕事'), findsOneWidget);
    expect(find.textContaining('settings.ini'), findsWidgets);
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
