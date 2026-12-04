package api

import (
	"log"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

const diagnosticTimingLimit = 64

type diagnosticTiming struct {
	started time.Time
	count   atomic.Uint64
}

// middleware 仅挂在鉴权后的目标 GET 路由；编号由本次运行实例关联，不读取客户端编号。
func (d *diagnosticTiming) middleware(route string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := d.count.Add(1)
		if id > diagnosticTimingLimit {
			c.Next()
			return
		}
		entered := time.Now()
		requestID := strconv.FormatUint(id, 10)
		c.Header("X-Diagnostic-Request-Id", requestID)
		c.Next()
		exited := time.Now()
		// panic 不会走到这里；取消的请求也不把 Writer 的默认 200 记为完成。
		if c.Request.Context().Err() != nil {
			return
		}
		log.Printf("event=diagnostic_timing route=%s request_id=%s enter_ns=%d exit_ns=%d duration_ns=%d status=%d",
			route, requestID, entered.Sub(d.started).Nanoseconds(), exited.Sub(d.started).Nanoseconds(),
			exited.Sub(entered).Nanoseconds(), c.Writer.Status())
	}
}
