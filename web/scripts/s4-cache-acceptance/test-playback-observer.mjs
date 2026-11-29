import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { test } from 'node:test';
import { installPlaybackObserver } from './playback-observer.mjs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');

test('native event capture retains element changes, same-path reload and between-sample interruptions', async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
    args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  try {
    const page = await browser.newPage();
    await page.addInitScript(installPlaybackObserver);
    await page.goto('about:blank');
    const trace = await page.evaluate(async () => {
      document.body.innerHTML = '<button aria-label="播放"></button><video data-testid="preview-media"></video>';
      const first = document.querySelector('video');
      await Promise.resolve();
      const fakePath = 'https://fixture.invalid/files/proxy/1_480.mp4';
      const setSource = video => Object.defineProperty(video, 'currentSrc', { value: fakePath });
      setSource(first);
      window.s4ContinuityArm({ startupMs: 1000, windowMs: 160, sampleMs: 500, maxGapMs: 600 });
      document.querySelector('button').click();
      first.dispatchEvent(new Event('playing'));
      await new Promise(resolve => setTimeout(resolve, 15));
      for (const type of ['pause', 'waiting', 'seeking', 'emptied', 'loadstart']) first.dispatchEvent(new Event(type));
      const second = first.cloneNode();
      setSource(second);
      first.replaceWith(second);
      await Promise.resolve();
      second.replaceWith(first);
      return window.s4ContinuityResult();
    });
    assert.equal(trace.samples.length, 0);
    assert.equal(trace.start.path, trace.finish.path);
    assert.equal(trace.start.element, trace.finish.element);
    assert.equal(trace.finish.generation, trace.start.generation + 2);
    assert.ok(trace.events.some(e => e.type === 'active changed' && e.video?.element !== trace.start.element));
    for (const type of ['pause', 'waiting', 'seeking', 'emptied', 'loadstart', 'element detached']) {
      assert.ok(trace.events.some(e => e.type === type), type);
    }
  } finally {
    await browser.close();
  }
});
