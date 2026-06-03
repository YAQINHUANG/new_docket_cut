// 导出分辨率档位 → 具体输出宽高。逻辑与后端 api.outputDims / resolutionShortSide 保持一致，
// 让前端能按当前输出比例展示每个档位的真实分辨率(bug7)。

export const RESOLUTION_TIERS: { label: string; short: number }[] = [
  { label: "480p", short: 480 },
  { label: "720p", short: 720 },
  { label: "1080p", short: 1080 },
  { label: "2k", short: 1440 },
  { label: "4k", short: 2160 },
];

// 由输出比例(如 "16:9")与短边像素计算输出宽高(均取偶数)。
export function outputDims(aspect: string, shortSide: number): [number, number] {
  let a = 16;
  let b = 9;
  const parts = aspect.split(":");
  if (parts.length === 2) {
    const x = parseFloat(parts[0].trim());
    const y = parseFloat(parts[1].trim());
    if (Number.isFinite(x) && x > 0) a = x;
    if (Number.isFinite(y) && y > 0) b = y;
  }
  // 4K 固定 4096×2160(用户要求)，非标准 16:9 计算的 3840
  if (shortSide >= 2160) {
    return a >= b ? [4096, 2160] : [2160, 4096];
  }
  let hi = a;
  let lo = b;
  if (b > a) {
    hi = b;
    lo = a;
  }
  const even = (n: number) => (n % 2 !== 0 ? n + 1 : n);
  const short = even(shortSide);
  const long = even(Math.round((shortSide * hi) / lo));
  return a >= b ? [long, short] : [short, long]; // 横屏宽为长边 / 竖屏高为长边
}

// 给定输出比例，返回各档位的下拉选项：value 仍是档位标签(后端据此计算)，label 带具体分辨率。
export function resolutionOptions(aspect: string): { value: string; label: string }[] {
  return RESOLUTION_TIERS.map(({ label, short }) => {
    const [w, h] = outputDims(aspect, short);
    return { value: label, label: `${label} (${w}×${h})` };
  });
}
