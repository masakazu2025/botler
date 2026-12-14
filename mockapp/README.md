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
「設定を見る」画面（一覧のフッターの「設定」）で、何をどこから読んだか、既定値を使った値、不正な値とその理由を確かめられます。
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
x=0                  ; ウィンドウ全体の左上の位置（ピクセル）
y=0
width=1280           ; ウィンドウ全体の大きさ（ピクセル、200 以上）
height=800
maximized=false      ; true なら最大化して起動する（true / false）

[font]
family=Yu Gothic UI  ; 画面全体とフッターの書体（空なら Yu Gothic UI）
size=13              ; フッターの文字の大きさ（8〜32 の整数）
```

`[window]` の位置と大きさは、タイトルバーと枠を含むウィンドウ全体のピクセルです。DPI は 100% 前提で、論理ピクセルと物理ピクセルを同じとして扱います。`maximized=true` のときは位置と大きさを使いません。
`[font]` の `family` は画面全体の文字の書体、`size` はフッターのボタンの文字の大きさです（数字用の等幅は変わりません）。
不正な値（整数でない、`width`・`height` が 200 未満、`size` が 8〜32 でないなど）は既定値に戻し、設定を見る画面に理由を出します。

### categories.csv（カテゴリのマスタ）

`%LOCALAPPDATA%\botler\mockapp\categories.csv`。なければ既定の 4 行（仕事・家・買い物・学習）で作ります。UTF-8（BOM 可）。

```
id,name,color
work,仕事,#3B82F6
```

`color` は `#RRGGBB` です。タスクが参照するカテゴリが csv から消えると、「（不明なカテゴリ）」と表示します。

### footer.csv（フッターのボタン）

`%LOCALAPPDATA%\botler\mockapp\footer.csv`。なければ既定の内容で作ります。UTF-8（BOM 可）。

```
screen,row,slot,button,key
list,1,2,編集,F2
list,2,1,検索,Shift+F5
```

| 列 | 内容 |
| --- | --- |
| `screen` | `list`（一覧）/ `new`（新規）/ `edit`（編集）/ `settings`（設定を見る） |
| `row` | 段。`1`（上）か `2`（下） |
| `slot` | 段の中の位置。`1`〜`12`（左から） |
| `button` | ボタン名。画面ごとに下の表のどれか |
| `key` | 押すキー。`F1`〜`F12`、または `Shift+F1`〜`Shift+F12` |

| 画面 | 使えるボタン |
| --- | --- |
| list | 新規（新規の画面へ）・編集（選んだタスクを編集）・削除（選んだタスクを確認つきで削除）・検索（絞り込み欄へフォーカス）・設定（設定を見る画面へ） |
| new | 登録（保存して戻る）・取消（保存せず戻る） |
| edit | 更新（保存して戻る）・削除（確認つきで削除して戻る）・取消（保存せず戻る） |
| settings | 戻る |

- すべての画面の下端に、2 段 × 12 スロットのボタンの列を置きます。割り当てのないスロットは空欄です
- ボタンには割り当てたキーと名前を「F2 編集」「⇧F5 検索」のように表示します（⇧ は Shift）。UIA のラベルはボタン名（「編集」）です
- 押したファンクションキー（Shift つきを含む）は、今の画面の割り当てで、そのボタンを押したのと同じ働きをします。割り当てのないキーは何もしません
- 不正な行は捨て、設定を見る画面に理由を出します。不正とみなすのは、知らない `screen`・`button`、範囲外の `row`・`slot`、F1〜F12 でない `key`、同じ画面で (`row`, `slot`) が重なる・`key` が重なる・`button` が重なる行です（先に書いた行を残します）
- 画面ごとに 1 行も残らなければ、その画面は既定の内容を使います。ヘッダーが違うときは全画面が既定の内容です

既定の内容：

```
screen,row,slot,button,key
list,1,1,新規,F1
list,1,2,編集,F2
list,1,3,削除,F3
list,2,1,検索,Shift+F5
list,2,12,設定,Shift+F12
new,1,1,登録,F9
new,1,2,取消,F2
edit,1,1,更新,F1
edit,1,8,取消,F8
edit,2,5,削除,F4
settings,1,12,戻る,F12
```

#### フッターの位置

中身の領域（ウィンドウのクライアント領域。幅 W・高さ H）の下端に、高さ 48px の段を 2 つ重ねます（フッター全体は 96px）。スロットの幅は W ÷ 12 です。
段 `row`（1 か 2）・スロット `slot`（1〜12）のボタンの中心は、中身の領域の左上を原点として次のとおりです。

```
x = (slot - 0.5) × W / 12
y = H - 48 × (2 - row) - 24      （1 段目は H - 72、2 段目は H - 24）
```

例：W=1280・H=800 のとき、1 段目スロット 2 は (160, 728)、2 段目スロット 12 は (1226.67, 776)。

### データベース

`%LOCALAPPDATA%\botler\mockapp\tasks.db`（SQLite）。場所は ini の `[database] path` で変えられます。

## タスクの項目

タイトル（必須）、メモ、カテゴリ（csv から選ぶ。なしも可）、期日（YYYY-MM-DD。日付ピッカーでも手入力でも可）、件数（0 以上の整数）、完了、作成日時、更新日時。
期日を過ぎた未完了のタスクは赤く表示します。

## ショートカット

画面ごとのボタンに割り当てたファンクションキー（F1〜F12、Shift+F1〜Shift+F12）は、フッターの節のとおりです。次のキーは固定です。

| キー | 動き |
| --- | --- |
| Ctrl+F | 絞り込み欄へフォーカス（一覧） |
| ↑ / ↓ | 一覧の行を選ぶ |
| Enter | 選んだタスクを編集（一覧） |
| Delete | 選んだタスクを削除（確認あり、一覧） |
| Ctrl+S | 保存（新規・編集） |
| Esc | 新規・編集の画面を閉じる（保存しない） |

## つくり

- `lib/models`：タスク・カテゴリ
- `lib/db`：保存先（SQLite と、テスト用のメモリ上の実装）
- `lib/settings`：レジストリ・ini・csv（カテゴリ・フッター）の読み込みと、読んだ結果（`AppConfig`）
- `lib/ui`：一覧・編集・設定を見る画面、フッター、テーマ
- `lib/win`：Windows のタイトルバーの題名を変える（win32 API）。ウィンドウの位置・大きさ・最大化は `windows/runner` が起動時に ini から読んで決める
