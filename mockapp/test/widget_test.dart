import 'package:botler_mockapp/main.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('入力して登録すると一覧に行が増え、入力欄は空に戻る', (tester) async {
    await tester.pumpWidget(const MainApp());
    await tester.enterText(find.bySemanticsLabel('氏名'), '山田太郎');
    await tester.enterText(find.bySemanticsLabel('件数'), '3');
    await tester.tap(find.text('登録'));
    await tester.pump();
    expect(find.text('山田太郎　3 件'), findsOneWidget);
    expect(find.text('山田太郎'), findsNothing);
  });

  testWidgets('どちらかが空なら行は増えない', (tester) async {
    await tester.pumpWidget(const MainApp());
    await tester.enterText(find.bySemanticsLabel('氏名'), '山田太郎');
    await tester.tap(find.text('登録'));
    await tester.pump();
    expect(find.byType(ListTile), findsNothing);
  });
}

