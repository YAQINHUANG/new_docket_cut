package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
)

func QuickHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return QuickHashFile(f)
}

// QuickHashFile 在已打开的文件句柄上计算快速指纹，避免校验路径后再次按可变路径打开文件。
func QuickHashFile(f *os.File) (string, error) {
	if f == nil {
		return "", fmt.Errorf("quick hash file: nil handle")
	}
	originalOffset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return "", fmt.Errorf("quick hash position: %w", err)
	}
	defer func() { _, _ = f.Seek(originalOffset, io.SeekStart) }()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	const chunk = 64 * 1024
	h := sha256.New()
	fmt.Fprintf(h, "size:%d\n", st.Size())
	head := make([]byte, chunk)
	n, err := f.Read(head)
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read head: %w", err)
	}
	h.Write(head[:n])
	if st.Size() > chunk {
		off := st.Size() - chunk
		if off < int64(n) {
			off = int64(n)
		}
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return "", fmt.Errorf("seek tail: %w", err)
		}
		tail := make([]byte, chunk)
		tn, err := f.Read(tail)
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("read tail: %w", err)
		}
		h.Write(tail[:tn])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ContentHash 计算文件完整内容的 SHA-256，用于异步处理前后的内容不可变性校验。
// QuickHash 只用于快速去重，不能替代此完整校验。
func ContentHash(path string) (string, error) {
	return ContentHashContext(context.Background(), path)
}

// ContentHashContext 计算文件完整内容 SHA-256，并在读取过程中响应取消。
func ContentHashContext(ctx context.Context, path string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return ContentHashFileContext(ctx, f)
}

// ContentHashFile 在已打开的普通文件句柄上计算完整内容 SHA-256，并恢复调用前的文件偏移。
// 导入请求先用同一个受控句柄建立完整 hash 基线，避免再次按可变路径打开源文件。
func ContentHashFile(f *os.File) (string, error) {
	return ContentHashFileContext(context.Background(), f)
}

// ContentHashFileContext 在已打开的文件句柄上计算完整内容 SHA-256，并响应取消。
func ContentHashFileContext(ctx context.Context, f *os.File) (string, error) {
	if f == nil {
		return "", fmt.Errorf("content hash file: nil handle")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	fileInfo, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("content hash stat: %w", err)
	}
	// 普通源文件需要恢复调用方偏移；管道等不可 seek 的句柄直接从当前
	// Reader 消费，便于关停时用 Close 打断阻塞 Read，也不误报 seek 错误。
	if fileInfo.Mode().IsRegular() {
		originalOffset, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return "", fmt.Errorf("content hash position: %w", err)
		}
		defer func() { _, _ = f.Seek(originalOffset, io.SeekStart) }()
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("content hash seek: %w", err)
		}
	}
// os.File 的 Read 没有 deadline；取消返回前 best-effort 关闭当前句柄，促使
// 可中断的管道/句柄读尽快返回。Go Windows 普通 regular/SMB 的同步 ReadFile
// 是否能被 Close 打断仍依赖运行时和文件系统，不能由此宣称跨环境保证。
// 调用方在取消后不应继续复用该句柄，导入关停路径正是如此。只在 hash 因取消
// 返回错误时关闭，避免成功 hash 与紧随其后的 context 取消竞态误关调用方仍要复用的句柄。
	hash, hashErr := contentHashReaderContext(ctx, f)
	if hashErr != nil && ctx.Err() != nil {
		_ = f.Close()
	}
	return hash, hashErr
}

// contentHashReaderContext 对任意 Reader 在每次读取前后响应取消。
// Reader 的单次 Read 可能阻塞；取消时立即返回，文件句柄调用方由上层负责关闭。
func contentHashReaderContext(ctx context.Context, reader io.Reader) (string, error) {
	if reader == nil {
		return "", fmt.Errorf("content hash reader: nil reader")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	h := sha256.New()
	if ctx.Done() == nil {
		return contentHashReader(reader, h)
	}
	// 用一个后台读取循环覆盖整个文件，而不是每个 chunk 创建一个 goroutine；
	// 取消时由上层关闭 os.File 促使当前 Read 返回，避免逐块 goroutine 的分配开销。
	type readResult struct {
		buf []byte
		n   int
		err error
	}
	readDone := make(chan readResult)
	readAck := make(chan struct{})
	stopRead := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 128*1024)
		for {
			n, err := reader.Read(buf)
			result := readResult{buf: buf, n: n, err: err}
			select {
			case readDone <- result:
			case <-stopRead:
				return
			}
			select {
			case <-readAck:
			case <-stopRead:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer close(stopRead)
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case result, ok := <-readDone:
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if !ok {
				return hex.EncodeToString(h.Sum(nil)), nil
			}
			if result.n > 0 {
				if _, err := h.Write(result.buf[:result.n]); err != nil {
					return "", fmt.Errorf("read content: %w", err)
				}
			}
			select {
			case readAck <- struct{}{}:
			case <-ctx.Done():
				return "", ctx.Err()
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if result.err == io.EOF {
				return hex.EncodeToString(h.Sum(nil)), nil
			}
			if result.err != nil {
				return "", fmt.Errorf("read content: %w", result.err)
			}
		}
	}
}

func contentHashReader(reader io.Reader, h hash.Hash) (string, error) {
	buf := make([]byte, 128*1024)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if _, err := h.Write(buf[:n]); err != nil {
				return "", fmt.Errorf("read content: %w", err)
			}
		}
		if readErr == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if readErr != nil {
			return "", fmt.Errorf("read content: %w", readErr)
		}
	}
}
