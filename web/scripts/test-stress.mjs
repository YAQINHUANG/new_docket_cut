// v5.32 P2-V31-TC-1: test:stress 脚本修复
//
// 背景：Vitest 4.x 移除了 `--repeat` 选项（v5.31 P2 defer 登记于
// docs/review-v5.31-adversarial-test-coverage.md §1.6）。
// 本脚本以跨平台 Node.js 循环方式复刻原 `vitest run --repeat N <file>` 语义：
// 重复运行 vitest N 次，汇总通过/失败次数，任一轮失败则退出码 1。
//
// 用法：
//   node scripts/test-stress.mjs <测试文件>           # 默认重复 10 次
//   STRESS_REPEAT=20 node scripts/test-stress.mjs <测试文件>
//   node scripts/test-stress.mjs <测试文件> --repeat 20  # 兼容旧 --repeat 参数
//
// 退出码：
//   0 = 全部轮次通过
//   1 = 至少一轮失败（含 vitest 启动失败）

import { spawnSync } from "node:child_process";
import process from "node:process";

// 解析参数：第一个非 --repeat 参数视为测试文件，--repeat N 指定重复次数（默认 10）
const args = process.argv.slice(2);
let repeat = 10;
const positional = [];
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--repeat" && i + 1 < args.length) {
    const n = Number.parseInt(args[i + 1], 10);
    if (Number.isFinite(n) && n > 0) {
      repeat = n;
      i++; // 跳过下一个参数
    } else {
      console.error(`[test-stress] 无效的 --repeat 值: ${args[i + 1]}`);
      process.exit(1);
    }
  } else if (args[i].startsWith("--repeat=")) {
    const n = Number.parseInt(args[i].slice("--repeat=".length), 10);
    if (Number.isFinite(n) && n > 0) {
      repeat = n;
    } else {
      console.error(`[test-stress] 无效的 --repeat 值: ${args[i]}`);
      process.exit(1);
    }
  } else {
    positional.push(args[i]);
  }
}

// 环境变量 STRESS_REPEAT 优先级低于命令行参数（命令行提供时已覆盖默认值）
if (process.env.STRESS_REPEAT && !args.some((a) => a.startsWith("--repeat"))) {
  const n = Number.parseInt(process.env.STRESS_REPEAT, 10);
  if (Number.isFinite(n) && n > 0) repeat = n;
}

if (positional.length === 0) {
  console.error("[test-stress] 用法: node scripts/test-stress.mjs <测试文件> [--repeat N]");
  console.error("示例: node scripts/test-stress.mjs src/EditorPage.test.tsx --repeat 10");
  process.exit(1);
}

console.log(`[test-stress] 目标: ${positional.join(" ")}`);
console.log(`[test-stress] 重复: ${repeat} 轮`);
console.log("");

let passed = 0;
let failed = 0;
const failedRounds = [];

for (let round = 1; round <= repeat; round++) {
  const startTs = Date.now();
  // 使用 spawnSync 同步执行 vitest，继承 stdio 以实时显示输出
  // Windows 下 npx 是 .cmd 批处理，必须 shell:true 才能正确解析
  const result = spawnSync("npx", ["vitest", "run", ...positional], {
    stdio: "inherit",
    cwd: process.cwd(),
    env: process.env,
    shell: process.platform === "win32",
  });
  const elapsed = ((Date.now() - startTs) / 1000).toFixed(1);

  if (result.status === 0) {
    passed++;
    console.log(`[test-stress] 第 ${round}/${repeat} 轮 PASS (${elapsed}s)`);
  } else {
    failed++;
    failedRounds.push(round);
    // status===null 表示进程未启动（如 npx 不在 PATH）；输出 error 以便诊断
    const detail =
      result.status === null && result.error
        ? `error=${result.error.message}`
        : `exit=${result.status}`;
    console.log(`[test-stress] 第 ${round}/${repeat} 轮 FAIL (${detail}, ${elapsed}s)`);
  }
  console.log("");
}

console.log("[test-stress] 汇总:");
console.log(`  通过: ${passed}/${repeat}`);
console.log(`  失败: ${failed}/${repeat}`);
if (failedRounds.length > 0) {
  console.log(`  失败轮次: ${failedRounds.join(", ")}`);
}

process.exit(failed === 0 ? 0 : 1);
