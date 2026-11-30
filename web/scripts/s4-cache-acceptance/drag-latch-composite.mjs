import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { activeBackendNode } from './continuation-probe.mjs';

export function frameCode(levels) {
  const code = levels.reduce((value, red, bit) => value + (red > 175 ? 2 ** bit : 0), 0);
  return { source: code >> 10, frame: code & 1023 };
}

export function compositePoints({ rect, videoHeight }) {
  const y = Math.floor(rect.y + rect.height * (Math.floor(235 * videoHeight / 480) + .5) / videoHeight);
  return Array.from({ length: 13 }, (_, bit) =>
    ({ x: Math.floor(rect.x + rect.width * (47 + bit * 61 + .5) / 854), y }));
}

export async function captureComposite(page, cdp, path, readFrame) {
  const before = await readFrame();
  if (!before) return null;
  const node = await activeBackendNode(cdp);
  const points = compositePoints(before.view);
  const bytes = await page.screenshot({ path, scale: 'css', type: 'png' });
  const levels = await page.evaluate(async ({ png, points }) => {
    const bytes = Uint8Array.from(atob(png), c => c.charCodeAt(0));
    const bitmap = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
    const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    ctx.drawImage(bitmap, 0, 0);
    return points.map(({ x, y }) => x >= 0 && x < bitmap.width && y >= 0 && y < bitmap.height ?
      ctx.getImageData(x, y, 1, 1).data[0] : null);
  }, { png: bytes.toString('base64'), points });
  const hits = await Promise.all(points.map(async point => {
    const result = await cdp.send('DOM.getNodeForLocation', { ...point, ignorePointerEventsNone: true });
    return result.backendNodeId;
  }));
  return { before, after: await readFrame(), node, afterNode: await activeBackendNode(cdp), points, hits, levels,
    sha256: createHash('sha256').update(bytes).digest('hex') };
}

export function verifyComposite(sample, target) {
  assert(sample?.before && sample.after, '缺少合成视口画面');
  const { before, after, node, afterNode, levels, hits } = sample;
  assert(node && node === afterNode && hits.length === 13 && hits.every(hit => hit === node),
    '标记像素未由当前视频绘制，画面被遮挡或归属变化');
  for (const frame of [before, after]) {
    assert(frame.paused && frame.visible && Object.entries(target).every(([key, value]) => frame[key] === value),
      '截图前后缺少暂停、可见的精确目标帧');
  }
  assert.equal(before.mono, after.mono, '截图期间更新了原生呈现帧');
  assert.deepEqual(before.active, after.active, '截图期间媒体元素或加载代际变化');
  assert.deepEqual(before.view, after.view, '截图期间视频位置变化');
  assert(levels.length === 13 && levels.every(Number.isInteger), '标记像素缺失或超出视口');
  assert.deepEqual(frameCode(levels), { source: target.source, frame: target.frame }, '合成截图的源或帧号不符');
}
