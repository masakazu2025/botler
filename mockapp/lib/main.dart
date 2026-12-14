import 'package:flutter/semantics.dart';
import 'package:material_ui/material_ui.dart';

import 'db/task_repository.dart';
import 'settings/app_config.dart';
import 'settings/registry_reader.dart';
import 'ui/app_theme.dart';
import 'ui/task_controller.dart';
import 'ui/task_list_page.dart';
import 'win/native_window.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // UIA から見えるよう、セマンティクスを常に有効にする
  SemanticsBinding.instance.ensureSemantics();

  var config = loadConfig(registry: WindowsRegistryReader());
  TaskRepository repo;
  try {
    repo = SqliteTaskRepository.open(config.dbPath);
  } catch (e) {
    config = config.withProblem(
      'データベース ${config.dbPath} を開けなかったので、メモリ上で動きます：$e',
    );
    repo = InMemoryTaskRepository();
  }
  final controller = TaskController(
    repo: repo,
    categories: config.categories,
    sort: config.sort,
    ascending: config.ascending,
    status: config.defaultStatus,
  );
  runApp(MockApp(config: config, controller: controller));
  // タイトルバーの題名は、最初のフレームでウィンドウができてから変える
  // 最大化・位置・大きさ（[window]）は、ちらつかず最初のフレームが確実に描かれるよう、
  // windows/runner がウィンドウを作るときに決める
  WidgetsBinding.instance.addPostFrameCallback(
    (_) => setNativeWindowTitle(config.windowTitle),
  );
}

class MockApp extends StatelessWidget {
  const MockApp({super.key, required this.config, required this.controller});
  final AppConfig config;
  final TaskController controller;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: config.windowTitle,
      debugShowCheckedModeBanner: false,
      themeMode: config.themeMode,
      theme: buildTheme(
        config.accent,
        Brightness.light,
        fontFamily: config.fontFamily,
      ),
      darkTheme: buildTheme(
        config.accent,
        Brightness.dark,
        fontFamily: config.fontFamily,
      ),
      home: TaskListPage(controller: controller, config: config),
    );
  }
}
