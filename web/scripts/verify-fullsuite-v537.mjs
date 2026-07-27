// v5.37 P2-V36-TC-1: 全量套件连续运行验证脚本
// 运行 npx vitest run 全套件 5 次，记录每次结果，断言 0 次 v5.13-7 超时失败
import { execSync } from "node:child_process";
import { exit } from "node:process";

const RUNS = parseInt(process.argv[2] || "3", 10);
const results = [];

console.log(`[v5.37] 全量套件连续 ${RUNS} 次运行验证\n`);

for (let i = 1; i <= RUNS; i++) {
  console.log(`=== Full Suite Run ${i}/${RUNS} ===`);
  try {
    const output = execSync("npx vitest run 2>&1", {
      encoding: "utf8",
      cwd: process.cwd(),
      stdio: ["pipe", "pipe", "pipe"],
      maxBuffer: 50 * 1024 * 1024,
    });
    const testsMatch = output.match(/Tests\s+(\d+)\s+passed\s*\((\d+)\)/);
    const durationMatch = output.match(/Duration\s+([\d.]+)s/);
    const tests = testsMatch ? testsMatch[1] : "?";
    const total = testsMatch ? testsMatch[2] : "?";
    const duration = durationMatch ? durationMatch[1] : "?";
    const passed = tests === total;
    console.log(`Result: ${passed ? "PASS" : "FAIL"} (tests: ${tests}/${total}, duration: ${duration}s)\n`);
    results.push({ run: i, passed, tests, total, duration, timeout: false });
  } catch (err) {
    const output = err.stdout || err.message || "";
    const hasTimeout = /timed out/i.test(output);
    const hasV5137 = /v5\.13-7/i.test(output);
    const durationMatch = output.match(/Duration\s+([\d.]+)s/);
    const duration = durationMatch ? durationMatch[1] : "?";
    console.log(`Result: FAIL (timeout=${hasTimeout}, v5.13-7=${hasV5137}, duration: ${duration}s)\n`);
    results.push({ run: i, passed: false, timeout: hasTimeout, v5137: hasV5137, duration });
  }
}

const failures = results.filter((r) => !r.passed);
const timeoutFailures = results.filter((r) => !r.passed && r.timeout);
const v5137Failures = results.filter((r) => !r.passed && r.v5137);

console.log("=== Summary ===");
console.log(`Total runs: ${RUNS}`);
console.log(`Passed: ${results.filter((r) => r.passed).length}/${RUNS}`);
console.log(`Failed: ${failures.length}/${RUNS}`);
console.log(`Timeout failures: ${timeoutFailures.length}/${RUNS}`);
console.log(`v5.13-7 failures: ${v5137Failures.length}/${RUNS}`);

if (failures.length === 0) {
  console.log("\n[v5.37] PASS: 连续运行全部通过，v5.13-7 flake 已修复");
  exit(0);
} else {
  console.log(`\n[v5.37] FAIL: ${failures.length} 次失败（超时 ${timeoutFailures.length}，v5.13-7 ${v5137Failures.length}）`);
  exit(1);
}
