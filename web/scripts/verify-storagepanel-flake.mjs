// v5.37 P2-V36-TC-1: StoragePanel.test.tsx flake 复现/验证脚本
// 连续运行 npx vitest run src/StoragePanel.test.tsx 5 次，断言全部 PASS
//
// 用途：
//   - 修复前（RED）：环境负载下可能复现 v5.13-7 / v5.13-5b 5s 测试超时
//   - 修复后（GREEN）：连续 5 次运行 0 次超时失败
//
// 背景：
//   - v5.36.1 §6.1 登记 StoragePanel.test.tsx v5.13-7 在全量套件下 5s waitFor 超时 flake
//   - v5.37 独立调试发现根因为 vitest 默认 test 超时 5s 不足（非 waitFor 超时），
//     环境负载下 jsdom setup/teardown 累积耗时使多 waitFor 测试整体超过 5s
//   - 修复方案：对 v5.13-7 / v5.13-5b 单独提高 per-test timeout 至 30000ms
//
// 运行：node scripts/verify-storagepanel-flake.mjs
// 退出码：0 = 5 次全部 PASS；1 = 至少 1 次失败

import { execSync } from "node:child_process";
import { exit } from "node:process";

const RUNS = 5;
const results = [];

console.log(`[v5.37] StoragePanel flake 验证：连续 ${RUNS} 次运行单文件\n`);

for (let i = 1; i <= RUNS; i++) {
  console.log(`--- Run ${i}/${RUNS} ---`);
  try {
    const output = execSync("npx vitest run src/StoragePanel.test.tsx 2>&1", {
      encoding: "utf8",
      cwd: process.cwd(),
      stdio: ["pipe", "pipe", "pipe"],
    });
    const passed = /Tests\s+\d+\s+passed\s*\(\d+\)/.test(output);
    const durationMatch = output.match(/Duration\s+([\d.]+)s/);
    const duration = durationMatch ? `${durationMatch[1]}s` : "?";
    console.log(`Result: ${passed ? "PASS" : "FAIL"} (duration: ${duration})\n`);
    results.push({ run: i, passed, duration });
  } catch (err) {
    const output = err.stdout || err.message || "";
    const hasTimeout = /timed out/i.test(output);
    const durationMatch = output.match(/Duration\s+([\d.]+)s/);
    const duration = durationMatch ? `${durationMatch[1]}s` : "?";
    console.log(`Result: FAIL (timeout=${hasTimeout}, duration: ${duration})\n`);
    results.push({ run: i, passed: false, timeout: hasTimeout, duration });
  }
}

const failures = results.filter((r) => !r.passed);
const timeoutFailures = results.filter((r) => !r.passed && r.timeout);

console.log("=== Summary ===");
console.log(`Total runs: ${RUNS}`);
console.log(`Passed: ${results.filter((r) => r.passed).length}/${RUNS}`);
console.log(`Failed: ${failures.length}/${RUNS}`);
console.log(`Timeout failures: ${timeoutFailures.length}/${RUNS}`);

if (failures.length === 0) {
  console.log("\n[v5.37] PASS: 连续 5 次运行全部通过，flake 已修复");
  exit(0);
} else {
  console.log(`\n[v5.37] FAIL: ${failures.length} 次失败（超时 ${timeoutFailures.length} 次）`);
  exit(1);
}
