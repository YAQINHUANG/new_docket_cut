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
    // 780 个测试串行运行仍 < 10s，性能可接受；--no-file-parallelism 已固化为默认行为。
    // v5.23 V5.22-FLAKY-1 修复: Vitest 4 移除了 poolOptions，singleFork 迁移为 top-level
    // fileParallelism: false（参考 https://vitest.dev/guide/migration#pool-rework）。
    fileParallelism: false,
  },
});
