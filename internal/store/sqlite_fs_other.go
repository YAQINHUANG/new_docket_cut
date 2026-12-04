//go:build !linux

package store

func sqliteOnSMB(string) bool { return false }
