//go:build !linux

package cli

// Reinject 在非 Linux 平台不做任何事：直接返回 false，由调用方按原名继续运行。
func Reinject(string) bool { return false }
