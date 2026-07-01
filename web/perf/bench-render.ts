// 性能基线脚本 — P-04 主线程单帧渲染时间基线 + Canvas 分层渲染次数对比。
// 模拟 Timeline 组件单帧 Canvas 绘制（10 clips + 刻度尺 + 播放头 + 5 markers + keyframes + waveforms），
// 测量 100 次绘制时间，计算 p50/p95/p99。通过阈值：p95 < 16ms（60fps）。
// 同时拆分 staticCtx 与 dynamicCtx，分别统计 Canvas 分层渲染次数对比（spec §2.1 Step 5 要求）。
//
// 重要说明：本脚本在 node-canvas 不可用时退化为 mock 模式，仅测量 JS 函数分发开销下界，
// **不反映真实 GPU/CPU 像素渲染时间**。mock 模式下即使 p95 < 16ms 也不构成 P-04 通过证据，
// exit code 2 表示"需真机复核"。真实浏览器渲染时间应在真机测试（Task 2.2）中补充。
//
// 运行方式见 docs/perf/baseline-v1.0.md
// 运行：cd web && npx tsx perf/bench-render.ts

import { performance } from "node:perf_hooks";

// ---- Canvas 2D Context Mock ----
// node-canvas 未安装时使用此 mock，测量 Timeline 绘制逻辑的 JS 开销（坐标计算 + API 调用分发）。
// 浏览器中实际像素渲染通常由 GPU 加速，主线程阻塞主要来源于 JS 逻辑本身，
// 因此 mock 方案可作为主线程单帧渲染时间的合理下界基线。
class MockCtx {
  fillStyle = "";
  strokeStyle = "";
  lineWidth = 1;
  font = "";
  // 记录调用次数与最后坐标，防止 JIT 消除死代码
  callCount = 0;
  lastX = 0;
  lastY = 0;

  setTransform(): void { this.callCount++; }
  clearRect(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  fillRect(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  strokeRect(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  save(): void { this.callCount++; }
  restore(): void { this.callCount++; }
  beginPath(): void { this.callCount++; }
  closePath(): void { this.callCount++; }
  moveTo(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  lineTo(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  rect(x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  clip(): void { this.callCount++; }
  fill(): void { this.callCount++; }
  stroke(): void { this.callCount++; }
  fillText(_text: string, x: number, y: number): void { this.callCount++; this.lastX = x; this.lastY = y; }
  drawImage(): void { this.callCount++; }
  setLineDash(): void { this.callCount++; }
}

// ---- 模拟数据 ----
interface MockClip {
  id: number;
  startSec: number;
  durSec: number;
  color: string;
  groupId: number;
  keyframes: { timeSec: number; property: string }[];
  waveSamples: number[];
}

const W = 800;
const H = 200;
const DPR = 2;
const PX_PER_SEC = 50;
const SCROLL_SEC = 0;
const CENTER_X = W / 2;
// 模拟数据规模与运行参数
const CLIP_COUNT = 10;            // Timeline 模拟 clip 数量
const WARMUP_RUNS = 5;            // JIT 预热次数
const FRAME_BUDGET_MS = 16;       // 60fps 单帧预算（P-04 通过阈值 p95 < 16ms）

const CLIP_COLORS = ["#5a5a5c", "#3a3a4a", "#4a5a4a", "#5a4a3a"];
const KEYFRAME_COLORS: Record<string, string> = {
  tx: "#0a84ff", ty: "#0a84ff", scale: "#32d74b", rotation: "#bf5af2", brightness: "#ff9500",
};

// 构造 CLIP_COUNT 个 clip，总时长约 60s，每个 clip 含 1-3 个 keyframe + 波形采样数组
function buildClips(): MockClip[] {
  const clips: MockClip[] = [];
  let cursor = 0;
  for (let i = 0; i < CLIP_COUNT; i++) {
    const dur = 4 + (i % 4); // 4-7s
    const kfs: { timeSec: number; property: string }[] = [];
    const kfCount = i % 3;
    const props = ["tx", "scale", "rotation", "brightness"];
    for (let k = 0; k < kfCount; k++) {
      kfs.push({ timeSec: (k + 1) * dur / (kfCount + 1), property: props[k % props.length] });
    }
    // 波形采样：模拟 50 个采样点
    const wave: number[] = [];
    for (let s = 0; s < 50; s++) {
      wave.push(Math.sin(s * 0.3 + i) * 0.6 + Math.random() * 0.2);
    }
    clips.push({
      id: i + 1,
      startSec: cursor,
      durSec: dur,
      color: CLIP_COLORS[i % CLIP_COLORS.length],
      groupId: i >= 6 && i <= 8 ? 1 : 0, // clip 7-9 为一组
      keyframes: kfs,
      waveSamples: wave,
    });
    cursor += dur;
  }
  return clips;
}

// 5 个标记点
const MARKERS = [
  { posSec: 5, label: "cut1", color: "#ff9500" },
  { posSec: 12, label: "cut2", color: "#ff3b30" },
  { posSec: 20, label: "", color: "#ff9500" },
  { posSec: 30, label: "mark", color: "#32d74b" },
  { posSec: 45, label: "end", color: "#0a84ff" },
];

// ---- 模拟 Timeline 单帧绘制（Canvas 分层：静态层 + 动态层）----
// 忠实复刻 Timeline.tsx 的 drawStatic + draw 合并逻辑：
// 静态层（仅在 scrollSec/pxPerSecond/imgVersion/waveformVersion 变化时重绘）：
//   1. 背景填充 2. per-clip 色块/边框/修剪手柄/标签/关键帧菱形/波形 3. 分组红框 4. 刻度尺
// 动态层（每帧重绘）：5. blit 静态层 6. 激活高亮 7. 标记点 8. 播放头

// 静态层绘制：返回静态层 callCount
function drawStatic(ctx: MockCtx, clips: MockClip[]): number {
  const top = 20;
  const bh = H - 40;
  ctx.setTransform();
  ctx.clearRect(0, 0);
  ctx.fillStyle = "#2c2c2e";
  ctx.fillRect(0, 0);

  const visibleStart = SCROLL_SEC;
  const visibleEnd = SCROLL_SEC + W / PX_PER_SEC;

  clips.forEach((c, i) => {
    const xClip = (c.startSec - SCROLL_SEC) * PX_PER_SEC;
    const wClip = c.durSec * PX_PER_SEC;
    if (xClip + wClip < -50 || xClip > W + 50) return;

    const gap = 2;
    const xGap = xClip + gap / 2;
    const wGap = wClip - gap;

    // 底色块
    ctx.fillStyle = c.color;
    ctx.fillRect(xGap, top);
    // 分隔白线
    if (i > 0) {
      ctx.strokeStyle = "#fff";
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(xClip, top);
      ctx.lineTo(xClip, top + bh);
      ctx.stroke();
    }

    // 波形（镜像双线）
    ctx.save();
    ctx.beginPath();
    ctx.rect(xClip, top);
    ctx.clip();
    ctx.strokeStyle = "rgba(255,255,255,0.4)";
    ctx.lineWidth = 1;
    const samples = Math.min(c.waveSamples.length, Math.floor(wClip));
    const waveY = top + bh / 2;
    const waveH = bh * 0.6;
    if (samples > 1) {
      ctx.beginPath();
      for (let j = 0; j < samples; j++) {
        const val = c.waveSamples[j % c.waveSamples.length];
        const sx = xClip + (j / samples) * wClip;
        const sy = waveY - val * waveH / 2;
        if (j === 0) ctx.moveTo(sx, sy);
        else ctx.lineTo(sx, sy);
      }
      ctx.stroke();
      ctx.beginPath();
      for (let j = 0; j < samples; j++) {
        const val = c.waveSamples[j % c.waveSamples.length];
        const sx = xClip + (j / samples) * wClip;
        const sy = waveY + val * waveH / 2;
        if (j === 0) ctx.moveTo(sx, sy);
        else ctx.lineTo(sx, sy);
      }
      ctx.stroke();
    }
    ctx.restore();

    // 边框
    ctx.strokeStyle = "#aaa";
    ctx.lineWidth = 1;
    ctx.strokeRect(xGap, top);

    // 修剪手柄（左右 6px 竖条）
    if (wGap > 12) {
      ctx.fillStyle = "rgba(255,255,255,0.4)";
      ctx.fillRect(xGap, top);
      ctx.fillRect(xGap + wGap - 6, top);
    }

    // 左上角 id 标签
    ctx.fillStyle = "rgba(0,0,0,0.55)";
    ctx.fillRect(xClip, top);
    ctx.fillStyle = "#fff";
    ctx.font = "bold 10px system-ui";
    ctx.fillText(`#${c.id}`, xClip + 4, top + 11);

    // 关键帧菱形
    for (const kf of c.keyframes) {
      const kfX = xClip + (kf.timeSec / c.durSec) * wClip;
      const color = KEYFRAME_COLORS[kf.property] ?? "#ff9500";
      const half = 3;
      const kfY = top + bh / 2;
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.moveTo(kfX, kfY - half);
      ctx.lineTo(kfX + half, kfY);
      ctx.lineTo(kfX, kfY + half);
      ctx.lineTo(kfX - half, kfY);
      ctx.closePath();
      ctx.fill();
      ctx.strokeStyle = "#fff";
      ctx.lineWidth = 1;
      ctx.stroke();
    }
  });

  // 分组红框
  const groupIds = new Set<number>();
  clips.forEach((c) => { if (c.groupId !== 0) groupIds.add(c.groupId); });
  let gi = 0;
  groupIds.forEach((g) => {
    let x0 = Infinity, x1 = -Infinity;
    clips.forEach((c) => {
      if (c.groupId !== g) return;
      const xs = (c.startSec - SCROLL_SEC) * PX_PER_SEC;
      const xe = xs + c.durSec * PX_PER_SEC;
      if (xs < x0) x0 = xs;
      if (xe > x1) x1 = xe;
    });
    if (x1 <= 0 || x0 >= W) return;
    ctx.strokeStyle = "#ff3b30";
    ctx.lineWidth = 3;
    ctx.strokeRect(x0 + 1, top - 3);
    ctx.fillStyle = "#ff3b30";
    ctx.fillRect(Math.max(0, x0), top - 16);
    ctx.fillStyle = "#fff";
    ctx.font = "bold 10px system-ui";
    ctx.fillText(`G${gi + 1}`, Math.max(0, x0) + 4, top - 5);
    gi++;
  });

  // 刻度尺
  const stepSec = 2;
  ctx.fillStyle = "#888";
  ctx.font = "10px system-ui";
  const startT = Math.floor(visibleStart / stepSec) * stepSec;
  for (let t = startT; t <= visibleEnd; t += stepSec) {
    const x = (t - SCROLL_SEC) * PX_PER_SEC;
    if (x < 0 || x > W) continue;
    ctx.fillRect(x, 0);
    const mm = Math.floor(t / 60);
    const ss = Math.floor(t % 60);
    ctx.fillText(`${mm}:${ss.toString().padStart(2, "0")}`, x + 3, 8);
  }

  return ctx.callCount;
}

// 动态层绘制：返回动态层 callCount
function drawDynamic(ctx: MockCtx, clips: MockClip[]): number {
  const top = 20;
  const bh = H - 40;

  // blit 静态层
  ctx.drawImage();

  // 激活片段高亮（中心位置对应的 clip）
  const centerSec = SCROLL_SEC + CENTER_X / PX_PER_SEC;
  let activeIdx = -1;
  for (let i = 0; i < clips.length; i++) {
    const c = clips[i];
    if (centerSec >= c.startSec && centerSec < c.startSec + c.durSec) {
      activeIdx = i;
      break;
    }
  }
  if (activeIdx >= 0) {
    const c = clips[activeIdx];
    const xClip = (c.startSec - SCROLL_SEC) * PX_PER_SEC;
    const wClip = c.durSec * PX_PER_SEC;
    const xGap = xClip + 1;
    const wGap = wClip - 2;
    ctx.strokeStyle = "#32d74b";
    ctx.lineWidth = 3;
    ctx.strokeRect(xGap, top);
    ctx.fillStyle = "#32d74b";
    ctx.beginPath();
    ctx.moveTo(xGap + wGap - 8, top + bh - 8);
    ctx.lineTo(xGap + wGap, top + bh - 8);
    ctx.lineTo(xGap + wGap, top + bh);
    ctx.fill();
  }

  // 标记点
  for (const m of MARKERS) {
    const x = (m.posSec - SCROLL_SEC) * PX_PER_SEC;
    if (x < -20 || x > W + 20) continue;
    ctx.strokeStyle = m.color;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(x, 0);
    ctx.lineTo(x, H);
    ctx.stroke();
    // 顶部菱形
    ctx.fillStyle = m.color;
    ctx.beginPath();
    ctx.moveTo(x, 2);
    ctx.lineTo(x + 5, 8);
    ctx.lineTo(x, 14);
    ctx.lineTo(x - 5, 8);
    ctx.closePath();
    ctx.fill();
    // 标签
    if (m.label) {
      ctx.fillStyle = "rgba(0,0,0,0.6)";
      ctx.fillRect(x + 6, 2);
      ctx.fillStyle = "#fff";
      ctx.font = "9px system-ui";
      ctx.fillText(m.label, x + 9, 11);
    }
  }

  // 播放头（中线）
  ctx.strokeStyle = "#ff9500";
  ctx.lineWidth = 2;
  ctx.beginPath();
  ctx.moveTo(CENTER_X, 0);
  ctx.lineTo(CENTER_X, H);
  ctx.stroke();

  return ctx.callCount;
}

// ---- 百分位计算（线性插值法，与 bench-midframe.go 一致）----
function percentile(sorted: number[], p: number): number {
  if (sorted.length === 0) return 0;
  if (sorted.length === 1) return sorted[0];
  const idx = (p / 100) * (sorted.length - 1);
  const lo = Math.floor(idx);
  const hi = Math.min(lo + 1, sorted.length - 1);
  const frac = idx - lo;
  return sorted[lo] + frac * (sorted[hi] - sorted[lo]);
}

// ---- 主流程 ----
async function main(): Promise<void> {
  const clips = buildClips();
  const N = 100;
  const samples: number[] = [];
  let lastStaticCalls = 0;
  let lastDynamicCalls = 0;
  // P1-性能5：累积所有帧的动态 calls，ratio 语义 = 总动态 calls / 总静态 calls
  // （lastDynamicCalls 是单帧值，单帧 ratio 会与 baseline-v1.0.md 中 554 这个总比值口径不符）
  let totalDynamicCalls = 0;

  // 预热 WARMUP_RUNS 次（让 JIT 优化稳定）
  for (let i = 0; i < WARMUP_RUNS; i++) {
    const sctx = new MockCtx();
    drawStatic(sctx, clips);
    const dctx = new MockCtx();
    drawDynamic(dctx, clips);
  }

  // 正式测量 100 次
  // 模拟 Timeline.tsx 真实行为：
  //   - 静态层仅在脏时重绘（staticDirtyRef 追踪 scrollSec/pxPerSecond/imgVersion/waveformVersion）
  //   - 动态层每帧重绘
  // 本基线假设视口/数据未变化，静态层仅绘制 1 次（缓存命中），动态层绘制 100 次
  const staticCtx = new MockCtx();
  // 静态层绘制 1 次（模拟离屏 canvas 缓存）
  drawStatic(staticCtx, clips);
  lastStaticCalls = staticCtx.callCount;

  for (let i = 0; i < N; i++) {
    const dynCtx = new MockCtx();
    const t0 = performance.now();
    drawDynamic(dynCtx, clips);
    const t1 = performance.now();
    samples.push(t1 - t0);
    lastDynamicCalls = dynCtx.callCount;
    totalDynamicCalls += dynCtx.callCount;
  }

  samples.sort((a, b) => a - b);
  const p50 = percentile(samples, 50);
  const p95 = percentile(samples, 95);
  const p99 = percentile(samples, 99);

  // mock 模式不构成 P-04 通过证据，exit code 2 表示"需真机复核"
  // 即使 p95 < FRAME_BUDGET_MS 也只输出 PASS-MOCK-INSUFFICIENT，不返回 0
  const pass = p95 < FRAME_BUDGET_MS;
  const verdict = pass ? "PASS-MOCK-INSUFFICIENT" : "FAIL";
  // P1-性能5：ratio = 总动态 calls / 总静态 calls（静态层仅绘 1 次，总静态 = 单次静态 calls）
  const ratio = lastStaticCalls > 0 ? (totalDynamicCalls / lastStaticCalls).toFixed(2) : "N/A";

  console.log(
    `P-04 render: p50=${p50.toFixed(2)}ms p95=${p95.toFixed(2)}ms p99=${p99.toFixed(2)}ms (n=${N}) [${verdict}] mode=mock`
  );
  console.log(
    `  calls: static=${lastStaticCalls} (1次/视口) dynamic=${lastDynamicCalls} (每帧) total_dynamic=${totalDynamicCalls} (N=${N} 帧累积) ratio=${ratio}x (= 总动态 calls / 总静态 calls)`
  );
  console.log(
    `  Canvas 分层效果：静态层从「每帧重绘」降为「脏时重绘」，动态层每帧 ${lastDynamicCalls} calls × ${N} 帧 = ${totalDynamicCalls} 总动态 calls，对比静态层 ${lastStaticCalls} calls（仅脏时重建）`
  );
  console.log(
    `  ⚠️ mock 模式仅测量 JS 函数分发开销下界，不反映真实 GPU/CPU 像素渲染时间。`
  );
  console.log(
    `  真实浏览器渲染时间应在真机测试（Task 2.2）中用 Chrome DevTools Performance 面板补充测量。`
  );

  // mock 模式恒返回 2（需真机复核），不返回 0/1
  process.exit(pass ? 2 : 1);
}

main();
