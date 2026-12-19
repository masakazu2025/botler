# Web（React）

- TypeScript（strict、any を使わない）・React・React Router・Bootstrap。ビルドは Vite
- いずれ Tailwind に移すので、Bootstrap は ui の中でだけ使う
  - ui：ボタン・表・入力などの見た目のコンポーネント。Bootstrap のクラス名と react-bootstrap はここだけ
  - features：画面ごとのコンポーネント。ui を組み合わせ、Bootstrap を直接使わない
  - pages：ルートに対応する画面。features を並べるだけ
- Server を呼ぶのは api だけ。型は Server の dataclass とそろえる
- 確かめは `bash .github/scripts/web.sh`（ESLint・tsc --noEmit・vitest・ビルド）
