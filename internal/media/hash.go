package media

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

func QuickHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	const chunk = 64 * 1024
	h := sha256.New()
	fmt.Fprintf(h, "size:%d\n", st.Size())
	head := make([]byte, chunk)
	n, _ := f.Read(head)
	h.Write(head[:n])
	if st.Size() > chunk {
		off := st.Size() - chunk
		if off < int64(n) {
			off = int64(n)
		}
		f.Seek(off, io.SeekStart)
		tail := make([]byte, chunk)
		tn, _ := f.Read(tail)
		h.Write(tail[:tn])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
