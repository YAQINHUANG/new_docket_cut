import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { execFile } from 'node:child_process';
import { readFile, realpath, writeFile } from 'node:fs/promises';
import { basename, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const exec = promisify(execFile);
const root = process.env.S4_TRIAL_OUT;
const origin = process.env.S4_TRIAL_ORIGIN;
assert.equal(new URL(origin).hostname, '127.0.0.1');
const mode = process.argv[2];
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
  args: ['--no-sandbox', '--disable-dev-shm-usage'] });
const context = await browser.newContext({ viewport: { width: 1050, height: 920 }, serviceWorkers: 'block' });
const page = await context.newPage();
page.setDefaultTimeout(7000);
const cdp = await context.newCDPSession(page);
await cdp.send('Network.enable');
const result = { mode, browser: browser.version(), errors: [], rows: [], traffic: [], network: [] };
const byId = new Map();
const mediaRequest = path => path.startsWith('/files/proxy/') || path.startsWith('/assets/__s4_frames/');
cdp.on('Network.requestWillBeSent', event => {
  const path = new URL(event.request.url).pathname;
  if (!mediaRequest(path)) return;
  const row = { path, requestId: event.requestId, wall: event.wallTime * 1000, start: event.timestamp,
    range: event.request.headers.Range, received: [], bytes: 0 };
  result.traffic.push(row);
  byId.set(event.requestId, row);
});
cdp.on('Network.requestServedFromCache', event => {
  const row = byId.get(event.requestId);
  if (row) row.cacheEvent = true;
});
cdp.on('Network.responseReceived', event => {
  const row = byId.get(event.requestId);
  if (!row) return;
  row.headersMs = (event.timestamp - row.start) * 1000;
  row.status = event.response.status;
  row.cache = event.response.fromDiskCache;
  row.contentLength = Object.entries(event.response.headers).find(([key]) => key.toLowerCase() === 'content-length')?.[1];
  row.contentRange = Object.entries(event.response.headers).find(([key]) => key.toLowerCase() === 'content-range')?.[1];
});
cdp.on('Network.dataReceived', event => {
  const row = byId.get(event.requestId);
  if (!row) return;
  row.bytes += event.dataLength;
  row.received.push([(event.timestamp - row.start) * 1000, row.bytes, event.encodedDataLength]);
});
cdp.on('Network.loadingFinished', event => {
  const row = byId.get(event.requestId);
  if (!row) return;
  row.endMs = (event.timestamp - row.start) * 1000;
  row.wireBytes = event.encodedDataLength;
});
cdp.on('Network.loadingFailed', event => {
  const row = byId.get(event.requestId);
  if (!row) return;
  row.endMs = (event.timestamp - row.start) * 1000;
  row.cancelled = event.canceled;
  row.error = event.errorText;
});
page.on('pageerror', e => result.errors.push(String(e)));

await page.addInitScript(() => {
  let armed;
  let newest;
  const events = [];
  const seen = new WeakSet();
  const swatch = document.createElement('canvas');
  swatch.width = 854;
  swatch.height = 480;
  const ctx = swatch.getContext('2d', { willReadFrequently: true });
  const clock = () => performance.timeOrigin + performance.now();
  const attach = () => {
    const video = document.querySelector('[data-testid="preview-media"]');
    if (!video || seen.has(video)) return;
    seen.add(video);
    const nextFrame = (_, meta) => {
      newest = { video, at: clock(), mediaTime: meta.mediaTime, processingMs: meta.processingDuration * 1000,
        expectedAt: performance.timeOrigin + meta.expectedDisplayTime, frames: meta.presentedFrames };
      if (video.isConnected) video.requestVideoFrameCallback(nextFrame);
    };
    video.requestVideoFrameCallback(nextFrame);
    for (const event of ['seeking', 'seeked', 'loadedmetadata', 'waiting']) {
      video.addEventListener(event, () => events.push({ event, at: clock(), nativeTime: video.currentTime }));
    }
  };
  new MutationObserver(attach).observe(document, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-testid'] });
  for (const event of ['click', 'pointerdown', 'pointerup']) {
    document.addEventListener(event, () => {
      if (armed?.event === event && armed.start === undefined) armed.start = clock();
    }, true);
  }
  function witness(surface) {
    ctx.drawImage(surface, 0, 0, 854, 480);
    const strip = ctx.getImageData(55, 235, 721, 1).data;
    const levels = Array.from({ length: 11 }, (_, bit) => strip[bit * 72 * 4]);
    const code = levels.reduce((value, level, bit) => value + (level > 175 ? 2 ** bit : 0), 0);
    return { ident: code >> 8, frame: code & 255, levels };
  }
  const visible = node => node?.getClientRects().length && getComputedStyle(node).visibility === 'visible';
  let lastTrial;
  window.s4FrameEvent = (event, detail) => {
    const row = { event, at: clock(), ...detail };
    events.push(row);
    if (event === 'present') lastTrial = row;
  };
  window.s4Arm = value => { armed = { ...value }; };
  window.s4Read = () => ({
    action: armed?.start, observed: armed?.observed, near: armed?.near,
    events: events.filter(e => armed?.start !== undefined && e.at >= armed.start),
  });
  function check() {
    if (armed?.start !== undefined && !armed.observed && !document.hidden) {
      const canvas = document.querySelector('[data-testid="s4-trial-frame"]');
      const trial = visible(canvas) && lastTrial?.at >= armed.start && canvas.dataset.presented === String(lastTrial.pts);
      const native = newest && newest.at >= armed.start && newest.video.dataset.testid === 'preview-media' && visible(newest.video) && newest.video.readyState >= 2;
      if (trial || native) {
        const target = trial ? canvas : newest.video;
        const pixels = witness(target);
        const pts = trial ? lastTrial.pts : Math.round(newest.mediaTime * 1000000);
        const row = { path: trial ? 'indexed' : 'native', pts, pixels, at: clock(),
          width: trial ? target.width : target.videoWidth,
          decodeMs: trial ? undefined : newest.processingMs, frameCallback: trial ? lastTrial.at : newest.at };
        armed.near = row;
        if (pixels.ident === armed.ident && pixels.frame === armed.frame && Math.abs(pts - armed.pts) <= 2) {
          armed.observed = { ...row, ms: row.at - armed.start };
        }
      }
    }
    requestAnimationFrame(check);
  }
  requestAnimationFrame(check);
});

const read = async path => {
  const response = await context.request.get(origin + path);
  assert(response.ok(), path + ' ' + response.status());
  return await response.json();
};
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
async function wait(fn, explanation, timeout = 10000) {
  const end = performance.now() + timeout;
  do {
    const value = await fn();
    if (value) return value;
    await delay(35);
  } while (performance.now() < end);
  throw Error(explanation);
}
const mainName = 'S4 frame trial';
const legacyName = 'S4 legacy frame trial';
const login = async () => {
  await page.goto(origin);
  result.assets = await page.locator('script[src]').evaluateAll(nodes => nodes.map(node => node.getAttribute('src')));
  await page.getByPlaceholder('用户名').fill('s3');
  await page.getByPlaceholder('密码').fill('s3-local-test');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await page.getByPlaceholder('新项目名').waitFor();
};
const project = async name => (await read('/api/projects')).projects.find(item => item.name === name);
const list = pid => read(`/api/projects/${pid}/sources`).then(reply => reply.sources);
const screen = async name => {
  await page.getByText(name, { exact: true }).click();
  await page.getByTestId('tab-cut').click();
};
const progress = page.getByRole('slider', { name: '进度', exact: true });
async function point(time) {
  const box = await progress.boundingBox();
  assert(box);
  const maximum = await wait(async () => Number(await progress.getAttribute('aria-valuemax')) || false, 'timeline is not ready');
  return { x: box.x + box.width * time / maximum, y: box.y + box.height / 2 };
}
const clickTime = async time => {
  const p = await point(time);
  await page.mouse.click(p.x, p.y);
};
async function setup(name, labels) {
  await page.getByPlaceholder('新项目名').fill(name);
  await page.getByRole('button', { name: '新建', exact: true }).click();
  await screen(name);
  const item = await project(name);
  await page.getByTestId('tab-src').click();
  const records = [];
  for (const ident of labels) {
    await page.locator('input[type=file]').first().setInputFiles(join(root, 'media', `s4-${ident}.mp4`));
    const source = await wait(async () => {
      const entries = await list(item.id);
      return entries.find(value => !records.some(i => i.id === value.id) && value.status === 'ready');
    }, 'real import did not generate two proxies', 25000);
    assert(source.proxy480);
    records.push({ id: source.id, ident });
    await page.locator('.list-item').filter({ has: page.getByText(basename(source.path), { exact: true }) })
      .getByRole('button', { name: '追加到末尾' }).click();
  }
  const clips = (await read(`/api/projects/${item.id}/clips`)).clips;
  assert.equal(clips.length, labels.length);
  for (const [i, clip] of clips.entries()) assert.equal(clip.source_id, records[i].id);
  await writeFile(join(root, name + '.json'), JSON.stringify({ pid: item.id, records, clips }));
}
const saved = name => readFile(join(root, name + '.json'), 'utf8').then(JSON.parse);
async function shape(limited) {
  const settings = limited ? { offline: false, latency: 260, downloadThroughput: 300 * 1024, uploadThroughput: 160 * 1024, connectionType: 'cellular3g' }
    : { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1, connectionType: 'ethernet' };
  await cdp.send('Network.emulateNetworkConditions', settings);
  const network = await page.evaluate(async () => {
    const start = performance.now();
    const r = await fetch('/__s4_calibration.bin?clock=' + Date.now(), { cache: 'no-store' });
    return { status: r.status, bytes: (await r.arrayBuffer()).byteLength, ms: performance.now() - start,
      rtt: navigator.connection?.rtt, downlink: navigator.connection?.downlink, effectiveType: navigator.connection?.effectiveType };
  });
  assert.equal(network.bytes, 65536);
  result.network.push({ limited, ...network });
}
async function observe(spec, action) {
  await page.evaluate(spec => window.s4Arm(spec), spec);
  const row = { ...spec, status: 'timeout' };
  result.rows.push(row);
  await action();
  const observed = await wait(async () => (await page.evaluate(() => window.s4Read())).observed, 'correct frame was not observed', 3000).catch(() => null);
  row.observation = await page.evaluate(() => window.s4Read());
  if (observed) row.status = observed.width === 854 ? 'observed' : 'unexpected-rendition';
  const actionAt = row.observation.action;
  if (Number.isFinite(actionAt)) {
    const end = observed?.at ?? (actionAt + 3000);
    row.requests = result.traffic.filter(r => r.wall <= end && (r.endMs === undefined || r.wall + r.endMs >= actionAt))
      .map(r => ({
        id: r.requestId, path: r.path, atMs: r.wall - actionAt, startBeforeAction: r.wall < actionAt,
        headersMs: r.headersMs, bytesAtPresent: r.received.findLast(([ms]) => r.wall + ms <= end)?.[1] ?? 0,
      }));
  }
  console.log(JSON.stringify({ stage: mode, group: row.group, cache: row.cache, ident: row.ident, frame: row.frame,
    status: row.status, ms: observed?.ms, near: row.observation.near && { code: row.observation.near.pixels.frame, pts: row.observation.near.pts },
    path: observed?.path }));
  return row;
}
const frameAt = (ident, frame) => (ident - 1) * 8 + frame / 25 + 0.003;
const target = (ident, frame, group, cache, event = 'pointerdown') => ({ ident, frame, pts: frame * 40000, group, cache, event });

try {
  await login();
  if (mode === 'legacy') {
    await setup(legacyName, [5]);
  } else if (mode === 'prepare') {
    await setup(mainName, [1, 2, 3, 4]);
  } else if (mode === 'pack') {
    const { pid, records } = await saved(mainName);
    const sources = await list(pid);
    const index = {};
    const quality = process.env.S4_TRIAL_CRF || '30';
    for (const { ident, id } of records) {
      const source = sources.find(item => item.id === id);
      const path = await realpath(source.proxy480);
      assert(path.startsWith(join(root, 'data', 'proxy') + '/'));
      const cmd = await exec('python3', [fileURLToPath(new URL('./pack.py', import.meta.url)), path,
        join(root, 'web/dist/assets/__s4_frames'), quality]);
      index[id] = { ...JSON.parse(cmd.stdout), proxy: source.proxy480, projectId: pid, ident };
    }
    await writeFile(join(root, 'index.json'), JSON.stringify(index, null, 2));
  } else if (mode === 'playback') {
    await screen(mainName);
    await shape(false);
    await clickTime(0.56);
    const video = page.getByTestId('preview-media');
    await page.getByRole('button', { name: '播放', exact: true }).click();
    const state = () => video.evaluate(v => {
      const q = v.getVideoPlaybackQuality();
      return { sec: v.currentTime, dropped: q.droppedVideoFrames, total: q.totalVideoFrames, hidden: document.hidden, paused: v.paused };
    });
    const start = await wait(async () => {
      const r = await state();
      return r.sec > 0.8 && !r.paused && !r.hidden && r;
    }, 'foreground playing');
    const end = await wait(async () => {
      const r = await state();
      return r.total - start.total >= 90 && r;
    }, '90 native video frames', 7000);
    result.playback = { start, end, presentedDelta: end.total - start.total, droppedDelta: end.dropped - start.dropped };
    await page.getByRole('button', { name: '暂停', exact: true }).click();
  } else {
    const index = mode === 'baseline' ? null : JSON.parse(await readFile(join(root, 'index.json'), 'utf8'));
    if (index) {
      await page.evaluate(index => { window.s4FrameIndex = index; }, index);
      result.codec = await page.evaluate(() => VideoDecoder.isConfigSupported({ codec: 'avc1.42c01f', codedWidth: 854, codedHeight: 480 }));
      assert(result.codec.supported);
    }
    await shape(false);
    await shape(true);
    if (mode === 'guards') {
      await screen(mainName);
      await observe(target(1, 80, 'initial', 'cold'), () => clickTime(frameAt(1, 80)));
      const last = await point(frameAt(1, 154));
      const middle = await point(frameAt(1, 113));
      const begin = result.traffic.length;
      await page.mouse.move(middle.x, middle.y);
      await page.mouse.down();
      await page.mouse.move(last.x, last.y, { steps: 4 });
      await delay(145);
      result.during = result.traffic.slice(begin);
      const release = await observe(target(1, 154, 'release', 'cold', 'pointerup'), () => page.mouse.up());
      assert.equal(result.during.length, 0);
      assert.equal(release.status, 'observed');
      // Two real seeks produce two target generations; only the final frame may be presented.
      const one = await point(frameAt(2, 149));
      const two = await point(frameAt(1, 152));
      const prior = result.traffic.length;
      const latest = await observe(target(1, 152, 'supersession', 'cold'), async () => {
        await page.mouse.click(one.x, one.y);
        await delay(75);
        await page.mouse.click(two.x, two.y);
      });
      result.switchRequests = result.traffic.slice(prior);
      assert.equal(latest.status, 'observed');
      assert(!latest.observation.events.some(e => e.event === 'present' && e.frame === 149));
      assert(result.switchRequests.some(request => request.path.endsWith('/149.bin') && request.cancelled));
      await page.getByTestId('s4-trial-frame').screenshot({ path: join(root, 'latest.png'), scale: 'css' });

      // Make the description stale in this fixture only. The real editor must use native video.
      const firstId = (await saved(mainName)).records[0].id;
      await page.evaluate(id => { window.s4FrameIndex[id].proxy += '.stale'; }, firstId);
      const stale = await observe(target(1, 121, 'stale-version-fallback', 'cold'), () => clickTime(frameAt(1, 121)));
      assert.equal(stale.observation.observed?.path, 'native');
      const view = page.getByTestId('preview-media');
      await page.getByRole('button', { name: '播放', exact: true }).click();
      await wait(async () => await view.evaluate(v => !v.paused && v.currentTime > 4.9), 'native playback after trial');
      await page.getByRole('button', { name: '暂停', exact: true }).click();
      await page.getByTestId('tab-export').click();
      await page.getByLabel('分辨率').selectOption('custom');
      await page.getByLabel('短边像素').fill('480');
      await page.getByLabel('编码').selectOption('libx264');
      await page.getByRole('button', { name: '开始导出', exact: true }).click();
      const { pid } = await saved(mainName);
      result.export = await wait(async () => {
        const row = await read(`/api/projects/${pid}/export`);
        if (row.status === 'failed') throw Error('Export failed');
        return row.status === 'done' && row;
      }, 'normal export job did not finish', 26000);
      const downloaded = await context.request.get(origin + result.export.file);
      assert(downloaded.ok());
      const save = join(root, 'guards-export.mp4');
      await writeFile(save, await downloaded.body());
      const { stdout } = await exec('ffprobe', ['-v', 'error', '-select_streams', 'v:0', '-show_entries', 'stream=nb_frames,codec_name', '-of', 'json', save]);
      result.exportProbe = JSON.parse(stdout);
      assert.equal(Number(result.exportProbe.streams[0].nb_frames), 800);
    } else {
      for (const cache of ['cold', 'warm']) {
        await observe(target(1, index ? 90 : 89, 'open', cache, 'click'), () => screen(mainName));
        for (const [a,b,label] of [[1,2,'ordinary'],[3,4,'textured']]) {
          if (a === 3) await observe(target(a, 17, 'setup', cache), () => clickTime(frameAt(a, 17)));
          for (const [ident, frame] of [[a,31],[a,115],[a,181],[b,39],[a,78],[b,143]]) {
            const group = label + (ident === a && [31,115,181].includes(frame) ? '-same' : '-cross');
            await observe(target(ident, frame, group, cache), () => clickTime(frameAt(ident, frame)));
          }
        }
        if (mode === 'frozen' && cache === 'warm') {
          await page.getByTestId('s4-trial-frame').screenshot({ path: join(root, 'textured.png'), scale: 'css' });
        }
        await page.getByRole('button', { name: '← 项目', exact: true }).click();
      }
      await screen(legacyName);
      for (const frame of [29,123]) await observe(target(5, frame, 'legacy-fallback', 'first'), () => clickTime(frame / 25 + 0.003));
    }
  }
} catch (error) {
  console.error(error);
  result.errors.push(error.stack);
  process.exitCode = 1;
} finally {
  await writeFile(join(root, mode + '.json'), JSON.stringify(result));
  await browser.close();
}
