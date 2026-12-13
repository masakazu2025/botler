# Build–Measure–Learn の分担

- 仮説を立てる・Learn：メインの Claude が人と話して決める。agent にしない。仮説を立てたら issue スキルで issue にする
- Build：言語ごとの agent に任せる。Go 1.10 は build-go110、Server（Python）は build-server、Web（React）は build-web。両方にまたがるときは Server を先に作る
- Measure：measure に任せる。Build をした agent には確かめさせない
- 実行ファイルは、Build の agent が作り終えたときにビルドして `local/` に置き、そのパスを返す。Measure はそれを使い、ビルドし直さない
- Build–Measure–Learn のあいだ、Claude から終わりを示唆しない（「仮説は当たりと言える」「push・PR してよいか」など）。結果と分かったことを伝えるところまでにし、区切るかどうかは人が考えて決める
- 記録は hypothesis-docs スキルで残す。Measure が返るたびにメインの Claude が `2-measure.md` に回を足し、Learn で人と決めたことを `3-learn.md` に書く
