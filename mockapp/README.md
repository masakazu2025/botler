# botler もどき（mockapp）

Windows を外から操作する道具を確かめるための、小さなタスク管理アプリ（Flutter の Windows デスクトップアプリ）です。
レジストリの変更、設定ファイル（ini・csv）の編集、文字列入力、ボタン押し、ショートカットキーを外から実行したとき、その結果が画面に出ることを確かめる相手として使います。

- Material 3。ダーク基調の寒色系で、すっきりしたフラットな見た目
- UIA から見えるよう、セマンティクスを常に有効にしています。主な部品には日本語のラベルを付けています
- タスクは SQLite に保存します

## ビルドと起動

Flutter SDK（Windows デスクトップ向け）が必要です。このフォルダー（`mockapp`）で実行します。

```
flutter pub get
flutter analyze
flutter test
flutter run -d windows
flutter build windows --release
```

出来上がりは `build\windows\x64\runner\Release\` です。フォルダーごと動かして `botler_mockapp.exe` を起動します。

## 設定の置き場所

設定は起動時に読み込みます。変えたあとは再起動すると反映されます（アプリ内から書き換える機能はありません）。
「設定を見る」画面（右上のスライダーのアイコン）で、何をどこから読んだか、既定値を使った値、不正な値とその理由を確かめられます。
値が不正なときは既定値に戻して動きます。

### レジストリ（見た目）

`HKEY_CURRENT_USER\Software\botler\mockapp` の文字列値（REG_SZ）です。キーや値がなければ既定値を使います。アプリはレジストリに書き込みません。

| 値 | 内容 | 既定 |
| --- | --- | --- |
| `Theme` | `light` / `dark` / `system` | `system` |
| `AccentColor` | `#RRGGBB`（配色のもとになる色） | `#22B8CF` |
| `WindowTitle` | ウィンドウのタイトルバーの題名 | `botler もどき` |

### settings.ini（動き）

`%LOCALAPPDATA%\botler\mockapp\settings.ini`。なければ既定の内容で作ります。`;` と `#` でコメント、UTF-8（BOM 可）。

```
[list]
sort=due             ; due / created / title
order=asc            ; asc / desc
default_status=open  ; all / open / done

[database]
path=                ; 空なら %LOCALAPPDATA%\botler\mockapp\tasks.db

[window]
maximized=true       ; false なら通常の大きさで起動する（true / false）
```

### categories.csv（カテゴリのマスタ）

`%LOCALAPPDATA%\botler\mockapp\categories.csv`。なければ既定の 4 行（仕事・家・買い物・学習）で作ります。UTF-8（BOM 可）。

```
id,name,color
work,仕事,#3B82F6
```

`color` は `#RRGGBB` です。タスクが参照するカテゴリが csv から消えると、「（不明なカテゴリ）」と表示します。

### データベース

`%LOCALAPPDATA%\botler\mockapp\tasks.db`（SQLite）。場所は ini の `[database] path` で変えられます。

## タスクの項目

タイトル（必須）、メモ、カテゴリ（csv から選ぶ。なしも可）、期日（YYYY-MM-DD。日付ピッカーでも手入力でも可）、件数（0 以上の整数）、完了、作成日時、更新日時。
期日を過ぎた未完了のタスクは赤く表示します。

## ショートカット

| キー | 動き |
| --- | --- |
| Ctrl+N | 新規タスク |
| Ctrl+F | 絞り込み欄へフォーカス |
| ↑ / ↓ | 一覧の行を選ぶ |
| Enter | 選んだタスクを編集 |
| Delete | 選んだタスクを削除（確認あり） |
| Ctrl+S | 保存（編集画面） |
| Esc | 編集画面を閉じる |
| F1 | ショートカット一覧を開く |

## つくり

- `lib/models`：タスク・カテゴリ
- `lib/db`：保存先（SQLite と、テスト用のメモリ上の実装）
- `lib/settings`：レジストリ・ini・csv の読み込みと、読んだ結果（`AppConfig`）
- `lib/ui`：一覧・編集・設定を見る画面、テーマ
- `lib/win`：Windows のタイトルバーの題名を変える（win32 API）
