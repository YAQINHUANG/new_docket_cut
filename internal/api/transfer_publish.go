package api

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func openTransferSubroot(parent *os.Root, rel string) (*os.Root, error) {
	return walkTransferSubroot(parent, rel, true)
}

// 逐级取得不跟随链接的目录句柄。只在 Go Root 与已验证句柄身份一致时使用该 Root。
func walkTransferSubroot(parent *os.Root, rel string, create bool) (*os.Root, error) {
	if !filepath.IsLocal(rel) {
		return nil, os.ErrInvalid
	}
	root, err := parent.OpenRoot(".")
	if err != nil || filepath.Clean(rel) == "." {
		return root, err
	}
	for _, part := range strings.Split(filepath.Clean(rel), string(os.PathSeparator)) {
		next, err := openTransferComponent(root, part, create)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func openTransferComponent(root *os.Root, part string, create bool) (*os.Root, error) {
	parent, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	checked, err := openTransferChild(parent, part, create)
	if err != nil {
		return nil, err
	}
	defer checked.Close()
	want, err := checked.Stat()
	if err != nil {
		return nil, err
	}
	child, err := root.OpenRoot(part)
	if err != nil {
		return nil, err
	}
	got, err := child.Lstat(".")
	if err != nil || !os.SameFile(want, got) {
		child.Close()
		return nil, errors.New("transfer directory changed")
	}
	return child, nil
}

func publishTransferDirectory(root *os.Root, from, to string) error {
	return publishTransferPath(root, from, to, true)
}

func publishTransferPath(root *os.Root, from, to string, directory bool) error {
	if !filepath.IsLocal(from) || !filepath.IsLocal(to) {
		return os.ErrInvalid
	}
	srcRoot, err := walkTransferSubroot(root, filepath.Dir(from), false)
	if err != nil {
		return err
	}
	defer srcRoot.Close()
	dstRoot, err := walkTransferSubroot(root, filepath.Dir(to), false)
	if err != nil {
		return err
	}
	defer dstRoot.Close()
	src, err := srcRoot.Open(".")
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := dstRoot.Open(".")
	if err != nil {
		return err
	}
	defer dst.Close()
	return publishTransferAt(src, filepath.Base(from), dst, filepath.Base(to), directory)
}
