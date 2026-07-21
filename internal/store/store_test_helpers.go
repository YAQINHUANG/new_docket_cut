//go:build test

// v5.23 SEC-22-1: 测试辅助方法移至独立文件 + //go:build test build tag。
// 防止 DBExecForTest/DBQueryRowForTest 编译进生产二进制（原位于 store.go 无 build tag）。
// 测试运行时需加 -tags test：go test -tags test ./... -short
// 跨包测试（如 api 包）可通过导出方法访问；_test.go 文件无法跨包导入故用 build tag 方案。
package store

import "database/sql"

// DBExecForTest v5.21 SEC-4 测试辅助：直接执行 SQL，绕过封装方法。
// 仅用于测试修改 created_at 等内部字段（生产代码不应调用）。
// 导出以便 api 包测试能从外部修改 store 内部状态。
func (s *Store) DBExecForTest(query string, args ...interface{}) error {
	_, err := s.db.Exec(query, args...)
	return err
}

// DBQueryRowForTest v5.21 P2-TC-2 测试辅助：直接查询单行，绕过封装方法。
// 仅用于测试断言内部状态（如剩余记录数）。生产代码不应调用。
func (s *Store) DBQueryRowForTest(query string, args ...interface{}) *sql.Row {
	return s.db.QueryRow(query, args...)
}
