// +build !windows

package win

// AcquireSingle は Windows 以外では何も確かめない。
func AcquireSingle() bool { return true }
