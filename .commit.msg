v4.0: 持续审查第10轮 - 4维度对抗性审查 0 P0/2 P1/6 P2全部修复

R1: 4维度并行审查(安全/正确性/性能/测试覆盖)发现8问题(2P1+6P2)
R2: 2独立子代理交叉复审发现1P2兼容性问题

修复项:
- P1-DOCKER-1: Dockerfile root-非root用户(useradd+USER app)
- P1-SRC-1: PreviewPlayer srcSec NaN/Infinity添加clipFps大于0守卫
- P2-ERR-1: 7处err.Error()泄露内部路径-新增logInternalError辅助函数
- P2-KF-1: handleAddKeyframe clipDur NaN添加isFinite检查
- P2-COLOR-1: colorFilter temperature/tint钳制[-1,1]
- P2-FETCH-1: fetchWithTimeout AbortSignal.any组合+兼容性降级
- P2-SNAP-1: snapSec返回{value,snapped}结构
- P2-TEST-1: snapSec空targets测试

验证: go build/go test(13包OK)/tsc(零错误)/vitest(677测试全绿)
文档: docs/review-v4.0-report.md + review-v4.0-adversarial.md(6攻击面全部闭合)