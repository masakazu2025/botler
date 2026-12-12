import 'package:flutter/semantics.dart';
import 'package:material_ui/material_ui.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // UIA から見えるよう、セマンティクスを常に有効にする
  SemanticsBinding.instance.ensureSemantics();
  runApp(const MainApp());
}

class MainApp extends StatelessWidget {
  const MainApp({super.key});

  @override
  Widget build(BuildContext context) {
    return const MaterialApp(
      title: 'botler もどき',
      home: Scaffold(body: RegisterPage()),
    );
  }
}

class RegisterPage extends StatefulWidget {
  const RegisterPage({super.key});

  @override
  State<RegisterPage> createState() => _RegisterPageState();
}

class _RegisterPageState extends State<RegisterPage> {
  final _name = TextEditingController();
  final _count = TextEditingController();
  final _rows = <String>[];

  @override
  void dispose() {
    _name.dispose();
    _count.dispose();
    super.dispose();
  }

  void _register() {
    final name = _name.text.trim();
    final count = _count.text.trim();
    if (name.isEmpty || count.isEmpty) return;
    setState(() => _rows.add('$name　$count 件'));
    _name.clear();
    _count.clear();
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          TextField(
            controller: _name,
            decoration: const InputDecoration(labelText: '氏名'),
          ),
          TextField(
            controller: _count,
            keyboardType: TextInputType.number,
            decoration: const InputDecoration(labelText: '件数'),
          ),
          const SizedBox(height: 16),
          ElevatedButton(onPressed: _register, child: const Text('登録')),
          const SizedBox(height: 16),
          Expanded(
            child: Semantics(
              label: '登録一覧',
              child: ListView.builder(
                itemCount: _rows.length,
                itemBuilder: (_, i) => ListTile(title: Text(_rows[i])),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
