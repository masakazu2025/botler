package main

import "testing"

func TestVersionDefault(t *testing.T) {
	if version != "dev" {
		t.Errorf("ビルドで埋め込まないときは dev：%q", version)
	}
}
