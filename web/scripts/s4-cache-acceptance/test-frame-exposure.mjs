import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { test } from 'node:test';
import { prepareExposure } from './frame-exposure.mjs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');

test('Chromium distinguishes picture, controls, and an inert opaque cover', async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
    args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  try {
    const page = await browser.newPage({ viewport: { width: 650, height: 420 } });
    const cdp = await page.context().newCDPSession(page);
    await page.setContent(`<main data-testid="preview-area" style="position:relative; width:600px; height:360px">
      <video data-testid="preview-media" style="position:absolute; inset:0; width:100%; height:100%; z-index:1; background:#236a9b"></video>
      <button aria-label="播放" style="position:absolute; left:40%; right:40%; bottom:0; height:26px; z-index:2">Play</button>
      <div id="inert-cover" style="position:absolute; inset:15% 10%; z-index:3; pointer-events:none; background:#bc6615" hidden></div>
    </main>`);
    const probe = await prepareExposure(page, cdp);
    const open = await probe.sample(true);
    assert.ok(open.hits.filter(p => p.region === 'core').every(p => p.kind === 'video'));
    assert.ok(open.hits.some(p => p.region === 'edge' && p.kind === 'control'));
    const output = process.env.S4_EXPOSURE_OUT;
    if (output) {
      await mkdir(output, { recursive: true });
      await page.screenshot({ path: join(output, 'control-edge.png') });
    }
    await page.locator('#inert-cover').evaluate(node => { node.hidden = false; });
    assert.equal(await page.evaluate(() => document.elementFromPoint(290, 170).tagName), 'VIDEO');
    const covered = await probe.sample();
    assert.ok(covered.hits.every(p => p.kind === 'ui-cover' && p.id === 'inert-cover'));
    if (output) await page.screenshot({ path: join(output, 'inert-cover.png') });
    await page.locator('#inert-cover').evaluate(node => { node.hidden = true; });
    await page.locator('video').evaluate(node => { node.style.visibility = 'hidden'; });
    const hidden = await prepareExposure(page, cdp);
    assert.equal(hidden.initial.visible, false);
    assert.deepEqual((await hidden.sample()).hits, []);
    if (output) await writeFile(join(output, 'hits.json'), JSON.stringify({ open, covered, hidden: hidden.initial }, null, 2) + '\n');
  } finally {
    await browser.close();
  }
});
