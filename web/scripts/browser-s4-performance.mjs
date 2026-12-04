import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile, readdir, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { basename, join } from 'node:path';
import { performance } from 'node:perf_hooks';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const origin = process.env.S4_ORIGIN;
const out = process.env.S4_OUT;
const fixtures = process.env.S4_FIXTURES;
assert.equal(new URL(origin).hostname, '127.0.0.1');
assert(out && fixtures);
const digest = bytes => createHash('sha256').update(bytes).digest('hex');
const media = ['S4-long.mp4', 'S4-short.mp4'];
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium', args: ['--no-sandbox', '--disable-dev-shm-usage'] });
const context = await browser.newContext({ viewport: { width: 1050, height: 920 }, serviceWorkers: 'block', hasTouch: true });
const page = await context.newPage();
page.setDefaultTimeout(10000);
const cdp = await context.newCDPSession(page);
const client = context.request;
const result = { version: browser.version(), media: Object.fromEntries(await Promise.all(media.map(async file => [file, digest(await readFile(join(fixtures, file)))]))),
  network: {}, opens: [], scrub: [], playback: [], reverse: [], drag: [], pinch: [], errors: [] };
const diagnostic = process.env.S4_DIAGNOSTIC === '1';
const traffic = [];
const mediaEvents = [];
const requests = new Map();
await cdp.send('Network.enable');
if (diagnostic) {
  cdp.on('Media.playerEventsAdded', event => mediaEvents.push(event));
  await cdp.send('Media.enable');
}
const isMedia = path => path.startsWith('/files/') || path.includes('reverse-preview') || /\/(thumb|strip|frame|frame-strip|waveform)(\/|$)/.test(path);
cdp.on('Network.requestWillBeSent', e => {
  const path = new URL(e.request.url).pathname;
  if (!isMedia(path)) return;
  const row = { path, method: e.request.method, at: performance.now(), time: e.timestamp };
  if (diagnostic) Object.assign(row, { requestId: e.requestId, wallStart: e.wallTime * 1000, range: Object.entries(e.request.headers).find(([key]) => key.toLowerCase() === 'range')?.[1] });
  requests.set(e.requestId, row);
  traffic.push(row);
});
cdp.on('Network.responseReceived', e => {
  const row = requests.get(e.requestId);
  if (row) {
    row.responseMs = (e.timestamp - row.time) * 1000;
    row.status = e.response.status;
    row.cached = e.response.fromDiskCache;
    row.type = e.response.mimeType;
    if (diagnostic) row.contentRange = Object.entries(e.response.headers).find(([key]) => key.toLowerCase() === 'content-range')?.[1];
  }
});
cdp.on('Network.dataReceived', e => {
  const row = requests.get(e.requestId);
  if (row) {
    row.receivedBytes = (row.receivedBytes ?? 0) + e.dataLength;
    if (diagnostic && row.path.startsWith('/files/proxy/')) {
      (row.chunks ??= []).push([(e.timestamp - row.time) * 1000, e.dataLength, row.receivedBytes]);
    }
  }
});
cdp.on('Network.loadingFinished', e => {
  const row = requests.get(e.requestId);
  if (row) {
    row.endMs = (e.timestamp - row.time) * 1000;
    row.bytes = e.encodedDataLength;
  }
});
cdp.on('Network.loadingFailed', e => {
  const row = requests.get(e.requestId);
  if (row) {
    row.endMs = (e.timestamp - row.time) * 1000;
    row.cancelled = e.canceled;
    row.error = e.errorText;
  }
});
page.on('pageerror', e => result.errors.push(String(e)));
const get = async path => {
  const response = await client.get(origin + path);
  assert(response.ok(), path + ': ' + response.status());
  return response.json();
};
const wait = async (fn, label, timeout = 20000) => {
  const until = performance.now() + timeout;
  do {
    const value = await fn();
    if (value) return value;
    await new Promise(resolve => setTimeout(resolve, 80));
  } while (performance.now() < until);
  throw Error(label);
};
await page.addInitScript(diagnostic => {
  const swatch = document.createElement('canvas');
  swatch.width = swatch.height = 1;
  const painter = swatch.getContext('2d', { willReadFrequently: true });
  let observation;
  const recent = [];
  const record = (video, name, time = performance.now(), extra = {}) => {
    if (!diagnostic) return;
    const ranges = Array.from({ length: video.buffered.length }, (_, i) => [video.buffered.start(i), video.buffered.end(i)]);
    recent.push({ name, time: performance.timeOrigin + time, src: video.currentSrc, currentTime: video.currentTime,
      ready: video.readyState, seeking: video.seeking, ranges, ...extra });
    if (recent.length > 1500) recent.shift();
  };
  function observe(video) {
    video.requestVideoFrameCallback((_, frame) => {
      const active = observation;
      if (active?.start !== undefined && !active.frame) {
        record(video, 'video-frame', performance.now(), { mediaTime: frame.mediaTime, presentedFrames: frame.presentedFrames,
          processingMs: frame.processingDuration === undefined ? undefined : frame.processingDuration * 1000 });
      }
      window.s4Inspection = { time: frame.mediaTime, currentTime: video.currentTime, seeking: video.seeking, visibility: document.visibilityState };
      if (active?.start !== undefined && frame.expectedDisplayTime >= active.start &&
          (!active.playing || !video.paused) && document.visibilityState === 'visible' && video.videoWidth > 0 &&
          video.getClientRects().length && video.dataset.testid === 'preview-media' &&
          (!active.src || video.currentSrc.includes(active.src)) && Math.abs(frame.mediaTime - active.target) <= active.tolerance) {
        painter.drawImage(video, video.videoWidth / 2 - 1, video.videoHeight / 2 - 1, 2, 2, 0, 0, 1, 1);
        const rgb = [...painter.getImageData(0, 0, 1, 1).data.slice(0, 3)];
        window.s4Inspection.rgb = rgb;
        if (active.color(rgb)) {
          requestAnimationFrame(() => {
            if (observation === active && !active.frame && video.dataset.testid === 'preview-media' &&
                getComputedStyle(video).visibility === 'visible' && Math.abs(video.currentTime - frame.mediaTime) <= 0.20) {
              active.frame = { ms: performance.now() - active.start, mediaTime: frame.mediaTime,
                expectedDisplayTime: frame.expectedDisplayTime - active.start, rgb, width: video.videoWidth,
                actionWall: performance.timeOrigin + active.start,
                src: video.currentSrc.startsWith('blob:') ? 'blob:' : new URL(video.currentSrc).pathname + new URL(video.currentSrc).search };
            }
          });
        }
      }
      if (video.isConnected) observe(video);
    });
  }
  const seen = new WeakSet();
  const attach = () => {
    const video = document.querySelector('[data-testid="preview-media"]');
    if (video && !seen.has(video)) {
      seen.add(video);
      if (diagnostic) for (const event of ['loadstart', 'loadedmetadata', 'loadeddata', 'progress', 'waiting', 'seeking', 'seeked', 'canplay', 'stalled', 'emptied']) {
        video.addEventListener(event, () => record(video, event));
      }
      observe(video);
    }
  };
  new MutationObserver(attach).observe(document, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-testid'] });
  for (const event of ['click', 'pointerdown', 'pointerup']) {
    document.addEventListener(event, () => {
      if (observation?.event === event && observation.start === undefined) observation.start = performance.now();
    }, true);
  }
  window.s4Arm = ({ target, tolerance, src, expected, event, playing }) => {
    observation = { target, tolerance, src, event, playing, color: ([r, g, b]) => {
      if (expected === 'yellow') return r > 150 && g > 150 && b < 110;
      if (expected === 'cyan') return r < 110 && g > 150 && b > 150;
      if (expected === 'magenta') return r > 150 && g < 110 && b > 150;
      if (expected === 'red') return r > 150 && g < 110 && b < 110;
      if (expected === 'green') return r < 110 && g > 150 && b < 110;
      return b > 150 && r < 110 && g < 110;
    } };
  };
  window.s4Frame = () => observation?.frame;
  window.s4History = () => ({ action: observation?.start === undefined ? null : performance.timeOrigin + observation.start, events: recent.slice() });
}, diagnostic);
const arm = (target, expected, src, tolerance = 0.10, event = 'pointerdown', playing = false) =>
  page.evaluate(spec => window.s4Arm(spec), { target, expected, src, tolerance, event, playing });
const actual = (timeout = 8000) => wait(() => page.evaluate(() => window.s4Frame()), 'correct displayed frame timed out', timeout);
const preview = page.getByTestId('preview-media');
const live = () => preview.evaluate(v => ({ src: v.currentSrc.replace(/blob:.*/, 'blob:'), time: v.currentTime, paused: v.paused, ready: v.readyState, width: v.videoWidth }));
const progress = page.getByRole('slider', { name: '进度', exact: true });
const slider = async target => {
  const box = await progress.boundingBox();
  assert(box);
  const max = Number(await progress.getAttribute('aria-valuemax'));
  return { x: box.x + box.width * target / max, y: box.y + box.height / 2 };
};
const seek = async target => {
  const point = await slider(target);
  await page.mouse.click(point.x, point.y);
};
const play = () => page.getByRole('button', { name: '播放', exact: true });
const pause = () => page.getByRole('button', { name: '暂停', exact: true });
const projectName = 'S4 synthetic controlled';
let id, stage = 'login', sourcePaths;
const clipData = () => get('/api/projects/' + id + '/clips');
async function sample(rows, spec, action, timeout) {
  const row = { ...spec };
  const begin = traffic.length;
  rows.push(row);
  try {
    await action();
    row.frame = await actual(timeout);
    row.status = 'observed';
  } catch (e) {
    row.status = 'timeout';
    row.error = e.message.split('\n')[0];
    row.video = await live().catch(() => null);
    row.inspection = await page.evaluate(() => window.s4Inspection).catch(() => null);
  }
  row.requests = traffic.slice(begin);
  if (diagnostic) {
    const history = await page.evaluate(() => window.s4History()).catch(() => null);
    if (history?.action) {
      const done = history.action + (row.frame?.ms ?? timeout ?? 8000);
      row.diagnostic = { action: history.action,
        inFlight: traffic.filter(item => item.wallStart < history.action && (item.endMs === undefined || item.wallStart + item.endMs >= history.action))
          .map(item => item.requestId),
        video: history.events.filter(item => item.time >= history.action - 250 && item.time <= done + 35) };
    }
  }
  console.log(JSON.stringify(row));
}
async function shape(limited) {
  const settings = limited ? { offline: false, latency: 260, downloadThroughput: 300 * 1024, uploadThroughput: 160 * 1024, connectionType: 'cellular3g' } :
    { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1, connectionType: 'ethernet' };
  await cdp.send('Network.emulateNetworkConditions', settings);
  const k = limited ? 'limited' : 'normal';
  const path = sourcePaths[0];
  await page.waitForTimeout(500);
  result.network[k] = await page.evaluate(async path => {
    const start = performance.now();
    const response = await fetch(path + (path.includes('?') ? '&' : '?') + 's4cal=' + Date.now(), { headers: { Range: 'bytes=0-65535' }, cache: 'no-store' });
    return { effectiveType: navigator.connection?.effectiveType, rtt: navigator.connection?.rtt,
      downlink: navigator.connection?.downlink, status: response.status, bytes: (await response.arrayBuffer()).byteLength, ms: performance.now() - start };
  }, path);
  result.network[k].settings = settings;
}
try {
  await page.goto(origin);
  result.assets = await page.locator('script[src]').evaluateAll(nodes => nodes.map(node => node.getAttribute('src')));
  await page.getByPlaceholder('用户名').fill('s3');
  await page.getByPlaceholder('密码').fill('s3-local-test');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await page.getByPlaceholder('新项目名').fill(projectName);
  await page.getByRole('button', { name: '新建', exact: true }).click();
  await page.getByText(projectName, { exact: true }).click();
  id = (await get('/api/projects')).projects.find(project => project.name === projectName).id;
  stage = 'prepare fixtures';
  await page.getByTestId('tab-src').click();
  await page.locator('input[type=file]').first().setInputFiles(media.map(file => join(fixtures, file)));
  const sources = await wait(async () => {
    const { sources } = await get('/api/projects/' + id + '/sources');
    return sources.length === 2 && sources.every(source => source.status === 'ready') && sources;
  }, 'proxy generation', 150000);
  for (const width of [1920, 1280]) {
    const source = sources.find(s => s.width === width);
    assert(source, JSON.stringify(sources.map(s => [s.id, s.width, s.path])));
    await page.locator('.list-item').filter({ has: page.getByText(basename(source.path), { exact: true }) }).getByRole('button', { name: '追加到末尾' }).click();
  }
  const { clips } = await clipData();
  assert.equal(clips.length, 2);
  result.sources = sources.map(s => ({ id: s.id, width: s.width, height: s.height, fps: s.fps, proxy480: !!s.proxy480 }));
  await page.getByTestId('tab-cut').click();
  sourcePaths = await wait(async () => {
    const path = await preview.evaluate(v => v.currentSrc && new URL(v.currentSrc).pathname + new URL(v.currentSrc).search);
    return path && [path];
  }, 'normal route');
  stage = 'normal and shaped first frame and scrub';
  for (const limited of [false, true]) {
    await shape(limited);
    const link = page.getByText(projectName, { exact: true });
    await page.getByRole('button', { name: '← 项目', exact: true }).click();
    const network = limited ? 'limited' : 'normal';
    for (const cache of ['cold', 'warm']) {
      await cdp.send('Network.setCacheDisabled', { cacheDisabled: cache === 'cold' });
      if (cache === 'warm') await page.getByRole('button', { name: '← 项目', exact: true }).click();
      const center = 430 / 2 / 60;
      await sample(result.opens, { network, cache, target: center }, async () => {
        await arm(center, 'yellow', undefined, 0.17, 'click');
        await link.click();
      });
      await page.getByTestId('tab-cut').click();
      for (const [target, srcTime, color, kind] of [[5, 5, 'yellow', 'same'], [25, 25, 'cyan', 'same'], [45, 45, 'magenta', 'same'], [61, 1, 'red', 'cross'], [63, 3, 'green', 'same'], [10, 10, 'yellow', 'cross']]) {
        await sample(result.scrub, { network, cache, target, kind }, async () => {
          const point = await slider(target);
          await arm(srcTime, color, undefined, 0.19);
          await page.mouse.click(point.x, point.y);
        });
      }
    }
  }
  stage = 'playhead and buffered cross-source play';
  await seek(59.36);
  await page.waitForTimeout(500);
  const clock = [];
  await play().click();
  for (let i = 0; i < 20; i++) {
    clock.push({ ...(await live()), center: Number(await progress.getAttribute('aria-valuenow')) });
    await page.waitForTimeout(72);
  }
  if (await pause().isVisible()) await pause().click();
  result.playback.push(clock);

  stage = 'weak drag and frame trace';
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  const timeline = page.getByLabel(/时间线预览，显示/);
  const rectangle = await timeline.boundingBox();
  assert(rectangle);
  await seek(61);
  await preview.evaluate(v => new Promise(resolve => {
    if (v.readyState >= 2 && !v.seeking) resolve();
    else v.addEventListener('seeked', resolve, { once: true });
  }));
  const trace = [];
  cdp.on('Tracing.dataCollected', event => trace.push(...event.value));
  await cdp.send('Tracing.start', { categories: 'blink.user_timing,devtools.timeline,disabled-by-default-devtools.timeline,disabled-by-default-devtools.timeline.frame', transferMode: 'ReportEvents' });
  const traceDone = new Promise(resolve => cdp.once('Tracing.tracingComplete', resolve));
  const x = rectangle.x + rectangle.width / 2;
  const y = rectangle.y + 12;
  await page.mouse.move(x, y);
  await page.evaluate(() => performance.mark('S4 drag start'));
  await page.mouse.down();
  await page.waitForTimeout(40);
  const begin = traffic.length;
  for (const delta of [45, 125, 210, 100, 245]) await page.mouse.move(x + delta, y, { steps: 4 });
  const releasedTarget = Number(await progress.getAttribute('aria-valuenow'));
  const gestureRequests = traffic.slice(begin);
  const desired = releasedTarget < 60 ? releasedTarget : releasedTarget - 60;
  const color = releasedTarget < 60 ? desired < 20 ? 'yellow' : desired < 40 ? 'cyan' : 'magenta' : desired < 2 ? 'red' : desired < 4 ? 'green' : 'blue';
  await sample(result.drag, { releasedTarget, gestureRequests }, async () => {
    await arm(desired, color, undefined, 0.24, 'pointerup');
    await page.mouse.up();
    await page.evaluate(() => performance.mark('S4 drag end'));
  });
  stage = 'pinch';
  const gestures = [];
  const pinch = async (label) => {
    await timeline.scrollIntoViewIfNeeded();
    const box = await timeline.boundingBox();
    const center = box.x + box.width / 2;
    const y = box.y + Math.floor(box.height / 2);
    const touchAt = (span) => [{ x: center - span, y, id: 1 }, { x: center + span, y, id: 2 }];
    const locations = await timeline.evaluate((canvas, points) => points.map(({ x, y }) => ({
      x, y, hitCanvas: document.elementFromPoint(x, y) === canvas,
    })), touchAt(150));
    const gesture = { label, locations };
    gestures.push(gesture);
    if (locations.some(point => !point.hitCanvas)) return false;
    await timeline.evaluate(canvas => {
      window.s4Pointers = [];
      const record = event => window.s4Pointers.push({ type: event.type, x: event.clientX, y: event.clientY, id: event.pointerId });
      for (const event of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel']) canvas.addEventListener(event, record, { signal: AbortSignal.timeout(5000) });
    });
    await page.evaluate(label => performance.mark('S4 ' + label + ' start'), label);
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: touchAt(38).slice(0, 1) });
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: touchAt(38) });
    for (const span of [57, 76, 100, 120, 150]) {
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: touchAt(span) });
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
    await page.evaluate(label => performance.mark('S4 ' + label + ' end'), label);
    gesture.events = await page.evaluate(() => window.s4Pointers);
    return true;
  };
  result.gestures = gestures;
  await seek(releasedTarget + 0.65);
  const markerSec = Number(await progress.getAttribute('aria-valuenow'));
  await page.getByRole('button', { name: '添加标记点' }).click();
  await wait(async () => {
    const response = await get('/api/projects/' + id + '/markers');
    return (Array.isArray(response) ? response : response.markers)?.length === 1;
  }, 'marker saved');
  await seek(releasedTarget);
  const markerPixel = () => timeline.evaluate(canvas => {
    const pixels = canvas.getContext('2d').getImageData(0, 4, canvas.width, 1).data;
    const positions = [];
    for (let i = 0; i < pixels.length; i += 4) {
      if (Math.abs(i / 4 - canvas.width / 2) > 5 && pixels[i] > 230 && pixels[i + 1] >= 125 && pixels[i + 1] <= 169 && pixels[i + 2] < 45) positions.push(i / 4);
    }
    return positions.length && positions.reduce((sum, x) => sum + x, 0) / positions.length;
  });
  const anchorBefore = Number(await progress.getAttribute('aria-valuenow'));
  const markerBefore = await wait(markerPixel, 'orange marker at initial scale').catch(() => null);
  const moved = await pinch('pinch');
  const markerAfter = moved ? await wait(async () => {
    const location = await markerPixel();
    return location && Math.abs(location - markerBefore) > 20 && location;
  }, 'orange marker at zoomed scale', 3000).catch(() => null) : null;
  const anchorAfter = Number(await progress.getAttribute('aria-valuenow'));
  const pixelsPerSecondBefore = markerBefore === null ? null : (markerBefore - rectangle.width / 2) / (markerSec - anchorBefore);
  const pixelsPerSecondAfter = markerAfter === null ? null : (markerAfter - rectangle.width / 2) / (markerSec - anchorAfter);
  result.pinch.push({ anchorBefore, anchorAfter, inputScale: 150 / 38, markerSec, markerBefore, markerAfter, pixelsPerSecondBefore, pixelsPerSecondAfter });
  stage = 'exact adjacent filmstrip frames at high zoom';
  try {
    await pinch('frame zoom');
    const startSheet = traffic.length;
    await seek(64);
    const colorsAtCut = await wait(async () => {
      const colors = await timeline.evaluate(canvas => {
        const paint = canvas.getContext('2d');
        return [-13, 13].map(offset => Array.from(paint.getImageData(canvas.width / 2 + offset, 43, 1, 1).data.slice(0, 3)));
      });
      const [green, blue] = colors;
      return green[1] > 180 && green[0] < 65 && green[2] < 65 &&
        blue[2] > 180 && blue[0] < 65 && blue[1] < 65 && colors;
    }, 'green frame 99 and blue frame 100 on visible timeline', 12000);
    result.filmstrip = { target: Number(await progress.getAttribute('aria-valuenow')), colorsAtCut,
      sheetRequests: traffic.slice(startSheet).filter(row => row.path.includes('/frame-strip/')) };
  } catch (error) {
    result.filmstrip = { error: error.message };
  }
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: false });
  await cdp.send('Tracing.end');
  await traceDone;
  const structured = JSON.stringify({ traceEvents: trace });
  await writeFile(join(out, 'trace.json'), structured);
  result.traceSha256 = digest(structured);
  const thread = trace.find(event => event.name === 'BeginMainThreadFrame');
  if (thread) {
    let start;
    const spans = [];
    const frameSpans = [];
    const marks = Object.fromEntries(trace.filter(event => event.name.startsWith('S4 ')).map(event => [event.name, event.ts]));
    for (const event of trace.filter(e => e.pid === thread.pid && e.tid === thread.tid).sort((a, b) => a.ts - b.ts)) {
      if (event.name === 'BeginMainThreadFrame') start = event.ts;
      if (event.name === 'Commit' && start !== undefined) {
        const ms = (event.ts + event.dur - start) / 1000;
        spans.push(ms);
        frameSpans.push({ start, ms });
        start = undefined;
      }
    }
    result.mainFramesMs = spans;
    result.mainFrameWorstMs = Math.max(...spans);
    result.activeFrameGroups = Object.fromEntries(['drag', 'pinch', 'frame zoom'].flatMap(label => {
      const from = marks['S4 ' + label + ' start'], to = marks['S4 ' + label + ' end'];
      if (!from || !to) return [];
      const active = frameSpans.filter(frame => frame.start >= from && frame.start < to + 17000).map(frame => frame.ms);
      const dispatch = trace.filter(event => event.name === 'EventDispatch' && event.pid === thread.pid &&
        event.tid === thread.tid && event.ts >= from && event.ts < to && /^(pointer|touch|mouse)/.test(event.args.data?.type ?? ''));
      return [[label, { active, dispatchMs: dispatch.map(event => event.dur / 1000) }]];
    }));
  }
  stage = 'reverse';
  for (const limited of [false, true]) {
    await shape(limited);
    for (const [name, position, expected] of [['six', 60.15, 'blue'], ['sixty', 0.15, 'magenta']]) {
      await page.getByTestId('tab-props').click();
      await seek(position);
      const summary = page.locator('summary').filter({ hasText: '高级' });
      if (!await page.getByRole('button', { name: /^倒放/ }).isVisible()) await summary.press('Enter');
      if (!await page.getByRole('button', { name: '倒放（已开启）', exact: true }).isVisible()) {
        await page.getByRole('button', { name: '倒放', exact: true }).click();
        await wait(async () => (await clipData()).clips[name === 'six' ? 1 : 0].reverse, 'saved reverse');
      }
      for (const cache of ['cold', 'pause-replay']) {
        await sample(result.reverse, { network: limited ? 'limited' : 'normal', name, cache }, async () => {
          await seek(position);
          await arm(0.23, expected, 'blob:', 0.23, 'click', true);
          await play().click();
        }, 18000);
        if (await pause().isVisible()) await pause().click();
      }
    }
  }
  stage = 'reverse request retired on switch';
  await seek(60.2);
  await seek(0.16);
  const switchStart = traffic.length;
  await play().click();
  const oldRequest = await wait(() => traffic.slice(switchStart).find(row => row.path.includes('reverse-preview')), 'long reverse request started');
  await seek(61);
  await wait(() => oldRequest.cancelled, 'old reverse request cancelled');
  const staging = join(out, 'data', 'export-staging');
  await wait(async () => (await readdir(staging)).length === 0, 'request-owned staging cleaned');
  await wait(async () => {
    const v = await live();
    return v.ready >= 2 && v.src.includes('/files/proxy/') && Math.abs(v.time - 4.96) <= 0.1;
  }, 'switched reverse clip displays the paused target');
  result.switch = { oldRequest, stagingAfter: await readdir(staging), selected: await live() };
  stage = 'done';
} catch (e) {
  result.errors.push({ stage, stack: e.stack });
  console.error(e);
  process.exitCode = 1;
} finally {
  result.traffic = traffic;
  if (diagnostic) await writeFile(join(out, 'media-events.json'), JSON.stringify(mediaEvents));
  await writeFile(join(out, 'metrics.json'), JSON.stringify(result, null, 2));
  await browser.close();
}
