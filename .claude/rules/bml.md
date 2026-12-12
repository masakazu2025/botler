# Build–Measure–Learn の分担

- 仮説を立てる・Learn：メインの Claude が人と話して決める。agent にしない
- Build：言語ごとの agent に任せる。Go 1.10 は build-go110
- Measure：measure に任せる。Build をした agent には確かめさせない
