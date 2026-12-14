import 'package:material_ui/material_ui.dart';

import '../models/category.dart';
import '../settings/app_config.dart';
import '../settings/footer.dart';
import '../settings/registry_reader.dart';
import 'app_theme.dart';
import 'footer_bar.dart';

/// 何をどこから読んだかを見せる画面。
class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key, required this.config});
  final AppConfig config;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final bindings = config.footer.of(FooterScreen.settings);
    final actions = <String, VoidCallback>{
      '戻る': () => Navigator.of(context).maybePop(),
    };
    return FooterKeys(
      bindings: bindings,
      actions: actions,
      child: Focus(
        autofocus: true,
        child: Scaffold(
          appBar: AppBar(
            title: const Text('設定を見る'),
            automaticallyImplyLeading: false,
          ),
          bottomNavigationBar: FooterBar(
            bindings: bindings,
            actions: actions,
            fontFamily: config.fontFamily,
            fontSize: config.fontSize,
          ),
          body: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 820),
              child: Semantics(
                label: '設定の内容',
                container: true,
                child: ListView(
                  padding: const EdgeInsets.all(24),
                  children: [
                    Text(
                      '設定は起動時に読み込みます。変えたあとは再起動すると反映されます。',
                      style: TextStyle(color: scheme.onSurfaceVariant),
                    ),
                    const SizedBox(height: 16),
                    _section(context, 'レジストリ（見た目）', [
                      _path('キー', 'HKCU\\${RegistryReader.keyPath}'),
                      for (final e in config.registryEntries)
                        _entry(context, e),
                    ]),
                    _section(context, 'settings.ini（動き）', [
                      _path(
                        'パス',
                        config.iniPath,
                        note: config.iniExisted ? null : '起動時に既定の内容で作成',
                      ),
                      for (final e in config.iniEntries) _entry(context, e),
                    ]),
                    _section(context, 'ウィンドウ（settings.ini の [window]）', [
                      _plain(
                        context,
                        '位置',
                        'x=${config.windowX}, y=${config.windowY}'
                            '${config.startMaximized ? '（最大化で起動）' : ''}',
                      ),
                      _plain(
                        context,
                        '大きさ（ウィンドウ全体）',
                        '${config.windowWidth} × ${config.windowHeight}',
                      ),
                    ]),
                    _section(context, 'フォント（settings.ini の [font]）', [
                      _plain(context, '書体', config.fontFamily),
                      _plain(context, '大きさ（フッター）', '${config.fontSize}'),
                    ]),
                    _section(context, 'categories.csv（カテゴリ）', [
                      _path(
                        'パス',
                        config.csvPath,
                        note: config.csvExisted ? null : '起動時に既定の内容で作成',
                      ),
                      if (config.categories.isEmpty)
                        _plain(context, '読めたカテゴリ', 'なし'),
                      for (final c in config.categories) _category(context, c),
                    ]),
                    _section(context, 'footer.csv（フッターのボタン）', [
                      _path(
                        'パス',
                        config.footerPath,
                        note: config.footerExisted ? null : '起動時に既定の内容で作成',
                      ),
                      for (final s in FooterScreen.values)
                        _footerScreen(context, s),
                    ]),
                    _section(context, 'データベース', [_path('パス', config.dbPath)]),
                    _section(context, '不正な値・問題', [
                      if (config.problems.isEmpty)
                        _plain(context, '', 'なし')
                      else
                        for (final p in config.problems)
                          Padding(
                            padding: const EdgeInsets.symmetric(vertical: 4),
                            child: Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Icon(
                                  Icons.warning_amber_rounded,
                                  size: 16,
                                  color: scheme.error,
                                ),
                                const SizedBox(width: 8),
                                Expanded(child: Text(p)),
                              ],
                            ),
                          ),
                    ]),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _footerScreen(BuildContext context, FooterScreen s) {
    final list = config.footer.of(s);
    final isDefault = config.footer.usedDefault[s] ?? false;
    final text = list.map(
      (b) => '${b.row}段目 スロット${b.slot}：${b.keyLabel} ${b.button}',
    );
    return Semantics(
      label: 'フッター ${s.csvName}',
      container: true,
      child: _row(
        context,
        '${s.csvName}（${s.label}）',
        SelectableText(text.join('\n'), style: monoStyle),
        trailing: _badge(context, isDefault ? '既定値を使用' : 'csvから読込', isDefault),
      ),
    );
  }

  Widget _badge(BuildContext context, String text, bool isDefault) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
      decoration: BoxDecoration(
        border: Border.all(color: isDefault ? scheme.outline : scheme.primary),
        borderRadius: BorderRadius.circular(3),
      ),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 12,
          color: isDefault ? scheme.onSurfaceVariant : scheme.primary,
        ),
      ),
    );
  }

  Widget _section(BuildContext context, String title, List<Widget> rows) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Semantics(
        label: title,
        container: true,
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    fontWeight: FontWeight.w700,
                    fontSize: 14,
                    color: scheme.primary,
                  ),
                ),
                const SizedBox(height: 8),
                Divider(color: scheme.outlineVariant),
                const SizedBox(height: 8),
                ...rows,
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _row(
    BuildContext context,
    String label,
    Widget value, {
    Widget? trailing,
  }) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 190,
            child: Text(
              label,
              style: TextStyle(color: scheme.onSurfaceVariant),
            ),
          ),
          Expanded(child: value),
          ?trailing,
        ],
      ),
    );
  }

  Widget _plain(BuildContext context, String label, String value) =>
      _row(context, label, SelectableText(value, style: monoStyle));

  Widget _path(String label, String value, {String? note}) => Builder(
    builder: (context) => _row(
      context,
      label,
      SelectableText(note == null ? value : '$value　（$note）', style: monoStyle),
    ),
  );

  Widget _entry(BuildContext context, SettingEntry e) {
    final scheme = Theme.of(context).colorScheme;
    final isDefault = e.source == '既定値';
    return Semantics(
      label: '${e.name} ${e.value} ${e.source}',
      container: true,
      child: _row(
        context,
        e.name,
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SelectableText(e.value, style: monoStyle),
            ?(e.problem == null
                ? null
                : Text(
                    e.problem!,
                    style: TextStyle(color: scheme.error, fontSize: 12),
                  )),
          ],
        ),
        trailing: Container(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 1),
          decoration: BoxDecoration(
            border: Border.all(
              color: isDefault ? scheme.outline : scheme.primary,
            ),
            borderRadius: BorderRadius.circular(3),
          ),
          child: Text(
            isDefault ? '既定値を使用' : '${e.source}から読込',
            style: TextStyle(
              fontSize: 12,
              color: isDefault ? scheme.onSurfaceVariant : scheme.primary,
            ),
          ),
        ),
      ),
    );
  }

  Widget _category(BuildContext context, Category c) {
    return _row(
      context,
      c.id,
      Row(
        children: [
          Container(width: 12, height: 12, color: c.color),
          const SizedBox(width: 8),
          Text(c.name),
          const SizedBox(width: 12),
          Text(toHex(c.color), style: monoStyle),
        ],
      ),
    );
  }
}
