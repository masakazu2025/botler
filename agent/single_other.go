// +build !windows

package main

// acquireSingle は Windows 以外では何も確かめない。
func acquireSingle() bool { return true }
