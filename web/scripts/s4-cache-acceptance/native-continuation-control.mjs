import assert from 'node:assert/strict';
import { createHash, randomUUID } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { setTimeout as sleep } from 'node:timers/promises';
import { installRangeObserver } from './range-observer.mjs';
import { activeBackendNode, captureNativeMedia, continuationTrace, holdMs, loopbackServer, now, recordHttp,
  weakNetwork } from './continuation-probe.mjs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const [fixture, output] = process.argv.slice(2);
const bytes = await readFile(fixture);
assert(bytes.length > 262144);
const path = '/synthetic-native-' + randomUUID() + '.mp4';
const stageSize = 128 * 1024;
const tailSize = 16 * 1024;
const raw = { mode: 'control', profile: weakNetwork, holdMs, path, stageSize, tailSize,
  fixture: createHash('sha256').update(bytes).digest('hex'), ...continuationTrace(), errors: [] };
let finishFirstResponse;
const server = await loopbackServer((req, res) => {
  if (req.url === '/') {
    res.writeHead(200, { 'Content-Type': 'text/html', 'Content-Security-Policy': "default-src 'none'; media-src 'self'" });
    res.end(`<!doctype html><meta charset="utf-8"><title>Native Range control</title>
      <video data-testid="preview-media" width="480" height="270" src="${path}" muted playsinline preload="auto"></video>
      <input aria-label="Drag control" type="range" value="20">`);
    return;
  }
  if (req.url !== path) { res.writeHead(404).end(); return; }
  const evidence = recordHttp(raw.server, req, res);
  const range = /^bytes=(\d+)-(\d*)$/.exec(req.headers.range);
  const start = range ? +range[1] : bytes.length;
  if (start >= bytes.length) { evidence(416, {}); res.writeHead(416).end(); return; }
  const first = raw.server.length === 1 && start === 0;
  const end = Math.min(range[2] ? +range[2] : bytes.length - 1, first ? stageSize - 1 : bytes.length - 1);
  const headers = { 'content-type': 'video/mp4', 'content-range': `bytes ${start}-${end}/${bytes.length}`,
    'content-length': end - start + 1, 'accept-ranges': 'bytes', 'cache-control': 'no-store' };
  evidence(206, headers);
  res.writeHead(206, headers);
  if (first && end === stageSize - 1) {
    res.write(bytes.subarray(0, stageSize - tailSize));
    finishFirstResponse = () => {
      raw.controlTailReleasedAt = now();
      res.end(bytes.subarray(stageSize - tailSize, stageSize));
    };
  } else {
    res.end(bytes.subarray(start, end + 1));
  }
});

let browser, page;
try {
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
    args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  raw.browser = browser.version();
  const context = await browser.newContext({ viewport: { width: 1050, height: 1140 }, serviceWorkers: 'block' });
  page = await context.newPage();
  const cdp = await context.newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  await cdp.send('Network.emulateNetworkConditions', weakNetwork);
  await captureNativeMedia(cdp, server.origin, raw);
  await page.addInitScript(installRangeObserver, { nativeAudit: true });
  await page.goto(server.origin);
  await page.bringToFront();
  await page.waitForFunction(() => document.querySelector('video').readyState >= 2, null, { timeout: 6000 });
  assert(finishFirstResponse, 'The first healthy partial response was not staged');
  raw.backend.before = await activeBackendNode(cdp);
  const drag = await page.getByRole('slider').boundingBox();
  assert(drag);
  await page.mouse.move(drag.x + drag.width * 0.2, drag.y + drag.height / 2);
  await page.evaluate(() => window.s4RangeArm('control'));
  await page.mouse.down();
  await page.mouse.move(drag.x + drag.width * 0.8, drag.y + drag.height / 2, { steps: 5 });
  await sleep(150);
  finishFirstResponse();
  await sleep(holdMs);
  await page.mouse.up();
  raw.backend.after = await activeBackendNode(cdp);
  await sleep(400);
} catch (error) {
  raw.errors.push(error.stack);
  console.error(error);
  process.exitCode = 1;
} finally {
  raw.dom = await page?.evaluate(() => window.s4RangeEvidence()).catch(() => null);
  await browser?.close();
  await server.close();
  await writeFile(output, JSON.stringify(raw));
}
