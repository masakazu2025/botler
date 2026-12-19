# 0001 Server を Python 3.12・Flask・SQLAlchemy 2.x・uv で作る

- ステータス：承認
- 日付：2026-12-19
- 関連する issue：#116

## コンテキスト

Server はローカルで動かす。Python は Windows 11 で使う。
Anaconda・pip・Flask 専用の拡張（Flask-SQLAlchemy など）を使わない理由は、記録に残っていない。

## 決定

Python 3.12 で書き、Flask と SQLAlchemy 2.x を使う。ライブラリは uv で入れる。Anaconda は使わず、pip も使わない。Flask 専用の拡張（Flask-SQLAlchemy など）は使わない。ローカルで動かすので、Flask の開発用サーバーで起動する。

## 結果

- ライブラリは `uv sync` で入れる。`pip` は使わない
- Flask の開発用サーバーで起動する
- Flask 専用の拡張（Flask-SQLAlchemy など）を使えない
