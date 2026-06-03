package media

import "time"

// Backoff 指数退避：第 attempt 次重试前等待 2^attempt 秒（0→1s,1→2s,2→4s）。
func Backoff(attempt int) time.Duration {
	d := time.Second
	for i := 0; i < attempt; i++ {
		d *= 2
	}
	return d
}

// RunWithRetry 最多执行 maxAttempts 次；失败后按 Backoff 退避（sleep 注入便于测试）。
func RunWithRetry(maxAttempts int, fn func() error, sleep func(time.Duration)) error {
	var err error
	for a := 0; a < maxAttempts; a++ {
		if err = fn(); err == nil {
			return nil
		}
		if a < maxAttempts-1 {
			sleep(Backoff(a))
		}
	}
	return err
}
