// 性能基线脚本：查询 SQLite 索引列表 + EXPLAIN QUERY PLAN
// 运行方式：go run docs/perf/list_indexes.go [-db data/app.db]
// 需在项目根目录运行（依赖 go.mod 中 modernc.org/sqlite）
// 退出码：0=全部查询使用索引（PASS）；1=打开/查询数据库失败；2=有查询未使用索引（FAIL）
//go:build ignore
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "data/app.db", "SQLite 数据库路径（相对项目根或绝对路径）")
	flag.Parse()
	if _, err := os.Stat(*dbPath); err != nil {
		log.Fatalf("db not found: %s: %v", *dbPath, err)
	}
	db, err := sql.Open("sqlite", *dbPath+"?mode=ro")
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	fmt.Println("== 索引列表 ==")
	rows, err := db.Query("SELECT name, tbl_name FROM sqlite_master WHERE type='index' AND name LIKE 'idx_%' ORDER BY name")
	if err != nil {
		log.Fatalf("query indexes: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, tbl string
		if err := rows.Scan(&name, &tbl); err != nil {
			log.Printf("scan error: %v", err)
			continue
		}
		fmt.Printf("  %s (table: %s)\n", name, tbl)
	}

	fmt.Println("\n== EXPLAIN QUERY PLAN ==")
	queries := []struct {
		name string
		sql  string
	}{
		{"clips by project+sortorder", "SELECT * FROM clips WHERE project_id=1 ORDER BY sort_order"},
		{"sources by project+hash", "SELECT * FROM sources WHERE project_id=1 AND quick_hash='abc'"},
		{"exports by project", "SELECT * FROM exports WHERE project_id=1"},
		{"markers by project+pos", "SELECT * FROM markers WHERE project_id=1 ORDER BY position_sec"},
		{"snaps by project+stack+seq", "SELECT * FROM snaps WHERE project_id=1 AND stack='undo' ORDER BY seq"},
		{"keyframes by clip+time", "SELECT * FROM keyframes WHERE clip_id=1 ORDER BY time_sec"},
		{"user_actions by project+created", "SELECT * FROM user_actions WHERE project_id=1 ORDER BY created_at"},
		// P1-性能2：补全 L-05/L-06/L-07 相关查询覆盖
		{"user_actions by project+id DESC (timeline)", "SELECT * FROM user_actions WHERE project_id=1 ORDER BY id DESC LIMIT 200"},
		{"user_actions by project+type IN (analyze)", "SELECT * FROM user_actions WHERE project_id=1 AND action_type IN ('delete','batch_delete','transform') ORDER BY id DESC LIMIT 100"},
		{"keyframes by project (join clips)", "SELECT k.* FROM keyframes k JOIN clips c ON k.clip_id = c.id WHERE c.project_id=1"},
		{"ai_plans by project", "SELECT * FROM ai_plans WHERE project_id=1 ORDER BY id DESC"},
		{"ai_suggestions by project", "SELECT * FROM ai_suggestions WHERE project_id=1 ORDER BY id DESC"},
	}

	// 自动断言：每个查询的 PLAN 必须包含 "USING INDEX"，否则 failCount++
	failCount := 0
	for _, q := range queries {
		fmt.Printf("\n[%s]\n  SQL: %s\n", q.name, q.sql)
		r, err := db.Query("EXPLAIN QUERY PLAN " + q.sql)
		if err != nil {
			fmt.Printf("  ERROR: %v\n", err)
			failCount++
			continue
		}
		planUsedIndex := false
		for r.Next() {
			var id, parent, notused int
			var detail string
			if err := r.Scan(&id, &parent, &notused, &detail); err != nil {
				log.Printf("plan scan error: %v", err)
				continue
			}
			fmt.Printf("  PLAN: %s\n", detail)
			// 检查是否使用索引（detail 包含 "USING INDEX" 或 "USING COVERING INDEX"）
			if strings.Contains(strings.ToUpper(detail), "USING INDEX") {
				planUsedIndex = true
			}
		}
		r.Close()
		if !planUsedIndex {
			fmt.Printf("  ⚠️ FAIL: 查询未使用索引（应出现 USING INDEX）\n")
			failCount++
		} else {
			fmt.Printf("  ✓ PASS: 查询使用了索引\n")
		}
	}

	fmt.Println("\n== 总结 ==")
	if failCount == 0 {
		fmt.Printf("✓ 全部 %d 个查询使用了索引 [PASS]\n", len(queries))
		os.Exit(0)
	}
	fmt.Printf("⚠ %d/%d 个查询未使用索引 [FAIL]\n", failCount, len(queries))
	os.Exit(2)
}

