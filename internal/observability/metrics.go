// Package observability 提供 v5.13 P3-1 占位接口，为未来接入 Prometheus / OpenTelemetry 预留扩展点。
//
// 当前仅定义接口，不引入任何第三方依赖（不引入 Prometheus client_golang）。
// 后续若接入真实指标系统，可在实现结构中添加 push / export 逻辑，调用方保持不变。
//
// 设计原则：
//   - 接口最小化：仅定义计数与计时两类原语
//   - 占位实现：DefaultTransferCounter / DefaultCleanupCounter 为 no-op，零开销
//   - 可插拔：通过 Deps 注入，测试可替换为 fake 实现
package observability

import "time"

// TransferCounter 转移任务计数器接口（v5.13 P3-1 占位）。
// 实现方可在 Record 调用时推送指标到 Prometheus / OpenTelemetry / 自建监控。
//
// 字段语义：
//   - category: 转移分类（proxy|strip|waveform|frames）
//   - targetDir: 目标目录绝对路径
//   - transferred: 成功转移文件数
//   - failed: 失败文件数（含截断后未列入 failed_files 的部分）
//   - updated: DB 更新成功的 source 数
//   - dbError: DB 更新是否出错（true 表示部分或全部失败）
//   - elapsed: 转移总耗时
type TransferCounter interface {
	Record(category, targetDir string, transferred, failed, updated int, dbError bool, elapsed time.Duration)
}

// CleanupCounter 清理任务计数器接口（v5.13 P3-1 占位）。
// 实现方可在 Record 调用时推送指标到监控系统。
//
// 字段语义：
//   - deleted: 删除文件数
//   - freedBytes: 释放字节数
//   - emergencyMode: 是否触发紧急模式
//   - skipped: 是否因已有清理进行中而跳过
//   - reason: 跳过原因（如 "already running"）
//   - elapsed: 清理总耗时
type CleanupCounter interface {
	Record(deleted int, freedBytes int64, emergencyMode, skipped bool, reason string, elapsed time.Duration)
}

// DefaultTransferCounter 占位实现，所有方法 no-op（v5.13 P3-1）。
// 当前仅做日志格式化（在 api.go 内 log.Printf key=value），不引入第三方指标依赖。
// 未来接入 Prometheus 时，可替换为 prometheus.NewCounterVec 实现并注入 Deps。
type DefaultTransferCounter struct{}

// Record no-op 实现，不产生任何副作用。
func (DefaultTransferCounter) Record(category, targetDir string, transferred, failed, updated int, dbError bool, elapsed time.Duration) {
}

// DefaultCleanupCounter 占位实现，所有方法 no-op（v5.13 P3-1）。
type DefaultCleanupCounter struct{}

// Record no-op 实现，不产生任何副作用。
func (DefaultCleanupCounter) Record(deleted int, freedBytes int64, emergencyMode, skipped bool, reason string, elapsed time.Duration) {
}
