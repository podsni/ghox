//go:build !windows

package ui

// EnableANSI is a no-op outside Windows: Unix terminals handle ANSI natively.
func EnableANSI() {}
