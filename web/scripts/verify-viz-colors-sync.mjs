// v5.36 C-8-后续-1: 数据可视化色双源维护构建期校验脚本
// 单一数据源约束：app.css 中 :root 定义的 --color-viz-* 与 ActionSummaryPanel.tsx 中
// ACTION_COLORS TS 常量必须值一致（canvas 2D context 不支持 CSS 变量，需 TS 镜像）。
// 本脚本在构建期 / CI 检测双源不一致，避免人工同步遗漏。
//
// 用法：node scripts/verify-viz-colors-sync.mjs
// 退出码：0 双源一致 / 1 不一致或解析失败

import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const __dirname = dirname(fileURLToPath(import.meta.url));
const appCssPath = join(__dirname, "..", "src", "app.css");
const tsxPath = join(__dirname, "..", "src", "ActionSummaryPanel.tsx");

const appCss = readFileSync(appCssPath, "utf-8");
const tsx = readFileSync(tsxPath, "utf-8");

// 1. 提取 app.css 中所有 --color-viz-* 变量定义
// 匹配形如：--color-viz-split: #0a84ff;
// 键名捕获组 1（kebab-case），值捕获组 2（hex 颜色，含 #）
const cssVarRe = /--color-viz-([\w-]+)\s*:\s*(#[0-9a-fA-F]+)\s*;/g;
const cssVars = new Map();
let m;
while ((m = cssVarRe.exec(appCss)) !== null) {
  cssVars.set(m[1], m[2].toLowerCase());
}

console.log(`[verify-viz-colors] app.css 中 --color-viz-* 变量数: ${cssVars.size}`);

// 2. 提取 ActionSummaryPanel.tsx 中 ACTION_COLORS TS 常量
// 匹配形如：split: "#0a84ff",       // 蓝   (--color-viz-split)
// 键名捕获组 1（camelCase），值捕获组 2（hex 颜色，含 #），CSS 变量名捕获组 3（kebab-case）
// 仅匹配行尾注释含 --color-viz- 的行，确保只校验双源约束的项
const tsConstRe = /(\w+)\s*:\s*"(#[0-9a-fA-F]+)"\s*,?\s*\/\/[^\n]*--color-viz-([\w-]+)/g;
const tsConsts = new Map();
const tsToCssName = new Map();
while ((m = tsConstRe.exec(tsx)) !== null) {
  tsConsts.set(m[1], m[2].toLowerCase());
  tsToCssName.set(m[1], m[3]);
}

console.log(`[verify-viz-colors] ActionSummaryPanel.tsx 中 ACTION_COLORS 双源约束项: ${tsConsts.size}`);

if (tsConsts.size === 0) {
  console.error("[verify-viz-colors] FAIL: 未在 ActionSummaryPanel.tsx 中匹配到任何带 --color-viz- 注释的颜色常量");
  console.error("  请检查 ACTION_COLORS 块是否每行均含 // ... (--color-viz-xxx) 注释");
  process.exit(1);
}

// 3. 逐项比对：每个 TS 常量在 CSS 中必须有对应变量且值一致
const mismatches = [];
const missingInCss = [];

for (const [tsKey, tsValue] of tsConsts) {
  const cssName = tsToCssName.get(tsKey);
  if (!cssVars.has(cssName)) {
    missingInCss.push({ tsKey, cssName: `--color-viz-${cssName}` });
    continue;
  }
  const cssValue = cssVars.get(cssName);
  if (tsValue !== cssValue) {
    mismatches.push({
      tsKey,
      cssName: `--color-viz-${cssName}`,
      tsValue,
      cssValue,
    });
  }
}

// 4. 输出报告
if (missingInCss.length === 0 && mismatches.length === 0) {
  console.log("[verify-viz-colors] PASS: ACTION_COLORS 与 --color-viz-* 双源一致");
  console.log(`  已校验 ${tsConsts.size} 项：`);
  for (const [tsKey, tsValue] of tsConsts) {
    const cssName = tsToCssName.get(tsKey);
    console.log(`    ${tsKey} === --color-viz-${cssName} === ${tsValue}`);
  }
  process.exit(0);
} else {
  console.error("[verify-viz-colors] FAIL: 双源不一致");
  if (missingInCss.length > 0) {
    console.error("\n  缺失（TS 中有但 CSS 中无对应变量）:");
    for (const { tsKey, cssName } of missingInCss) {
      console.error(`    ${tsKey} → ${cssName}`);
    }
  }
  if (mismatches.length > 0) {
    console.error("\n  值不一致:");
    for (const { tsKey, cssName, tsValue, cssValue } of mismatches) {
      console.error(`    ${tsKey} (TS=${tsValue}) ≠ ${cssName} (CSS=${cssValue})`);
    }
  }
  console.error("\n  修复方法：同步修改 app.css 与 ActionSummaryPanel.tsx，确保值一致");
  process.exit(1);
}
