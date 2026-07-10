v4.1: 持续审查第11轮 - 5轴对抗性审查 0 P0/1 P1/3 P2全部修复

R1: 5轴(架构/可读性/正确性/错误处理)深度对抗性审查发现4问题(1P1+3P2)

修复项:
- P1-ERR-BOUNDARY-1: 新增ErrorBoundary.tsx组件包裹App防止白屏崩溃
- P2-SSE-1: SSE goroutine添加defer recover保护

已知债务记录:
- P2-SIZE-1: api.go 4590行建议拆分
- P2-SIZE-2: EditorPage.tsx 1804行建议拆分

正面发现: 无循环依赖/无any滥用/无死代码/无重复handler模式
外键完整/状态机完整/无错误吞噬/命名清晰/注释质量高

验证: go build/go test(13包OK)/tsc(零错误)/vitest(677测试全绿)
文档: docs/review-v4.1-report.md + review-v4.1-adversarial.md(2攻击面全部闭合)