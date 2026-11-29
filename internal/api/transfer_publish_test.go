//go:build linux || darwin || windows

package api

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestS1TransferNativePublication(t *testing.T) {
	root, err := os.OpenRoot(canonicalTransferTempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	stage, err := openTransferSubroot(root, filepath.Join("staging", "job"))
	if err != nil {
		t.Fatal(err)
	}
	stage.Close()
	if err := root.Mkdir("target", 0o700); err != nil {
		t.Fatal(err)
	}

	file, dest := filepath.Join("staging", "file"), filepath.Join("target", "file")
	if err := root.WriteFile(file, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(dest, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishTransferPath(root, file, dest, false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("同名文件发布 = %v", err)
	}
	if got, err := root.ReadFile(dest); err != nil || string(got) != "existing" {
		t.Fatalf("已有目标内容 = %q, %v", got, err)
	}
	if err := root.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := publishTransferPath(root, file, dest, false); err != nil {
		t.Fatal(err)
	}
	a, err := root.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	b, err := root.Stat(dest)
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("文件发布未保留暂存文件的身份: %v", err)
	}

	dir, destDir := filepath.Join("staging", "job"), filepath.Join("target", "job")
	if err := root.WriteFile(filepath.Join(dir, "asset"), []byte("complete"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir(destDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := publishTransferDirectory(root, dir, destDir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("同名空目录发布 = %v", err)
	}
	if err := root.Remove(destDir); err != nil {
		t.Fatal(err)
	}
	if err := publishTransferDirectory(root, dir, destDir); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile(filepath.Join(destDir, "asset")); err != nil || string(got) != "complete" {
		t.Fatalf("目录发布内容 = %q, %v", got, err)
	}
	if _, err := root.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("目录发布后暂存路径 = %v", err)
	}
}

func TestS1TransferNativeRejectsParentLink(t *testing.T) {
	root, err := os.OpenRoot(canonicalTransferTempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	if err := root.Mkdir("real", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink("real", "alias"); err != nil {
		t.Skipf("此测试环境无法创建目录链接: %v", err)
	}
	if child, err := openTransferSubroot(root, filepath.Join("alias", "nested")); err == nil {
		child.Close()
		t.Fatal("通过目录链接创建了转移目标")
	}
	if _, err := root.Stat(filepath.Join("real", "nested")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("链接目标被修改: %v", err)
	}
	if err := root.WriteFile("stage", []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishTransferPath(root, "stage", filepath.Join("alias", "file"), false); err == nil {
		t.Fatal("通过目录链接发布了文件")
	}
	if _, err := root.Stat(filepath.Join("real", "file")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("文件发布修改了链接目标: %v", err)
	}
}
