//go:build !linux

package api

import "os"

const confirmedCleanupSupported = false

func cleanupFileIdentity(os.FileInfo) string { return "" }

func removeConfirmedCleanupEntry(*os.Root, string, os.FileInfo) error {
	return errCleanupUnsupported
}

func recordStagingOwnerAt(*os.Root, string, string, string) {}

func hasStagingOwner(*os.Root, string, string, os.FileInfo) bool { return false }
