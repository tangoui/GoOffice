//go:build !darwin && !windows && !linux

package shell

func writeXLSClipboard(string, string) bool    { return false }
func readXLSClipboard() (string, string, bool) { return "", "", false }
