//go:build !linux

package api

import "os"

const confirmedCleanupSupported = false

func cleanupParentCapability(*os.File) error { return errCleanupUnsupported }

func cleanupFileIdentity(os.FileInfo) string { return "" }

func removeConfirmedCleanupEntry(*os.Root, string, os.FileInfo) error {
	return errCleanupUnsupported
}

func removeOwnedStagingDirectory(*os.Root, string, os.FileInfo) error {
	return errCleanupUnsupported
}

func removeCleanupEntry(*os.Root, string, os.FileInfo, string) error {
	return errCleanupUnsupported
}

func recordStagingOwnerAt(*os.Root, string, string, string, os.FileInfo) {}

func writeStagingOwnerAt(*os.Root, string, string, string, os.FileInfo) error {
	return errCleanupUnsupported
}

func clearUploadStagingOwner(*os.File) {}

func hasStagingOwner(*os.Root, string, string, os.FileInfo) bool { return false }
