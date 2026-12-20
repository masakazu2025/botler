// Package win は Windows の API を呼ぶ一番小さな操作だけを持つ。
// 順番・待ち・やり直し・範囲の確かめといった判断は、呼ぶ側（package main）に置く（#104）。
// Windows 用のコードは *_windows.go にある。
package win
