import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": "http://localhost:8080", "/files": "http://localhost:8080" } },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: "./src/setupTests.ts",
    passWithNoTests: true,
    // v5.23 V5.22-FLAKY-1: 禁用文件级并发，避免 EditorPage.test.tsx:302 在并发模式下
    // waitFor(() => screen.getByText(/a.mp4/)) 超时 flaky。
    // v5.24 PERF-P2-4 实测基准数据（Windows / Node 20.x / Vitest 4.1.8 / 781 tests / 36 files）：
    //   - tests: 31.06s（实际用例执行）
    //   - environment: 57.83s（jsdom setup/teardown 串行累积）
    //   - 总耗时: 108.11s（含 transform/setup/import + tests + environment）
    // 注：原「< 10s」声明为早期估算，v5.24 实测已超出。稳定性 > 速度的权衡仍成立，
    // 但若测试规模继续增长需重新评估，详见 docs/perf/vitest-singlefork-benchmark.md。
    // v5.23 V5.22-FLAKY-1 修复: Vitest 4 移除了 poolOptions，singleFork 迁移为 top-level
    // fileParallelism: false（参考 https://vitest.dev/guide/migration#pool-rework）。
    fileParallelism: false,
  },
});
