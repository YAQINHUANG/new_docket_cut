import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile, writeFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { basename, join } from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { installPlaybackObserver } from './playback-observer.mjs';
import { installRangeObserver } from './range-observer.mjs';
import { activeBackendNode, captureNativeMedia, continuationTrace, holdMs, startProductObserver,
  weakNetwork } from './continuation-probe.mjs';
import { prepareExposure } from './frame-exposure.mjs';
import { findSyntheticEncoder, encoderSnapshot, restrictEncoder, clockTicksPerSecond } from './export-cpu-probe.mjs';
const exec = promisify(execFile);

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const nativeContinuation = process.env.S4_CACHE_MODE === 'm03-native-continuation';
const nativeTrace = nativeContinuation && continuationTrace();
const gateway = nativeContinuation && await startProductObserver(process.env.S4_CACHE_ORIGIN, nativeTrace.server);
const origin = gateway ? gateway.origin : process.env.S4_CACHE_ORIGIN;
const root = process.env.S4_CACHE_OUT;
assert.equal(new URL(origin).hostname, '127.0.0.1');
const deadlineMs = 5000;
const diagnostic = process.env.S4_CACHE_MODE === 'diagnostic';
const feedback = process.env.S4_CACHE_MODE === 'feedback';
const feedbackCheck = process.env.S4_CACHE_MODE === 'm03-feedback-check';
const cpuDiagnostic = process.env.S4_CACHE_MODE === 'm03-export-cpu';
const rangePolicy = process.env.S4_CACHE_MODE === 'm03-range-policy';
const rangeRecheck = rangePolicy && process.env.S4_RANGE_RECHECK === 'midline';
const continuity = process.env.S4_CACHE_MODE === 'm03-continuity' || cpuDiagnostic || rangePolicy || nativeContinuation;
const defaultWorker = continuity && !cpuDiagnostic && process.env.S4_CACHE_WORKER === 'default';
const rangePlan = [
  { name: 'slider-same', surface: 'slider', anchor: [1, 150], target: [1, 477] },
  { name: 'slider-cross', surface: 'slider', anchor: [2, 385], target: [3, 100] },
  { name: 'slider-reverse', surface: 'slider', anchor: [3, 150], via: [4, 70], target: [2, 480] },
  { name: 'midline-same', surface: 'midline', anchor: [3, 80], target: [3, 275] },
  { name: 'midline-cross', surface: 'midline', anchor: [1, 597], firstDx: -9, target: [2, 125] },
  { name: 'midline-reverse', surface: 'midline', anchor: [2, 99], via: [2, 150], target: [1, 550] },
];
const playbackBudget = { startupMs: 5000, windowMs: 8000, sampleMs: 200, maxGapMs: 600, repeats: 2 };
const cpuPlan = { arms: ['inherited', 'one-cpu', 'one-cpu', 'inherited'], encoderWaitMs: 35000,
  settleMs: 4000, exposureIntervalMs: 400, exposureMaxCostMs: 35, minimumCpuDifference: 1 };
const midline = process.env.S4_CACHE_MODE === 'm03-midline' || feedbackCheck;
const m03 = process.env.S4_CACHE_MODE === 'm03' || midline || continuity;
const profile = weakNetwork;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
  args: ['--no-sandbox', '--disable-dev-shm-usage'] });
const context = await browser.newContext({ viewport: { width: 1050, height: midline || continuity ? 1140 : 920 },
  ...(!defaultWorker ? { serviceWorkers: 'block' } : {}) });
const page = await context.newPage();
page.setDefaultTimeout(8000);
const cdp = await context.newCDPSession(page);
await cdp.send('Network.enable');
if (nativeContinuation) {
  await cdp.send('DOM.enable');
  await captureNativeMedia(cdp, origin, nativeTrace);
}
const raw = { browser: browser.version(), profile, deadlineMs, requests: [], rows: [], playback: [], jobs: [],
  fixture: [], screenshots: [], errors: [], editorRequests: [], guards: [] };
if (m03) Object.assign(raw, { mode: 'm03', gesture: midline ? 'midline' : 'progress-slider', timelineRequests: [] });
if (continuity) Object.assign(raw, { measurement: 'foreground-continuity', playbackBudget,
  workerMode: defaultWorker ? 'default' : 'blocked', gesture: 'both' });
if (cpuDiagnostic) Object.assign(raw, { cpuPlan, gesture: 'none-during-measurement' });
if (nativeContinuation) Object.assign(raw, { measurement: 'native-continuation', native: nativeTrace, holdMs,
  gesture: 'one-same-source-progress-slider' });
if (rangePolicy) Object.assign(raw, { measurement: 'range-policy', quietAfterReleaseMs: 400,
  rangePlan: rangeRecheck ? rangePlan.filter(gesture => gesture.surface === 'midline') : rangePlan,
  pointerHoldMs: 200, midlineFirstHoldMs: 390 });
const media = new Map();
cdp.on('Network.requestWillBeSent', event => {
  const pathname = new URL(event.request.url).pathname;
  const proxy = pathname.startsWith('/files/proxy/');
  const timeline = m03 && /^\/api\/projects\/\d+\/sources\/\d+\/(?:waveform|strip\/.+|frame-strip\/.+)$/.test(pathname);
  if (!proxy && !timeline && !/^\/api\/projects\/\d+(?:\/(?:sources|clips|markers))?$/.test(pathname)) return;
  const row = { id: event.requestId, pathname, start: event.wallTime * 1000, tick: event.timestamp,
    range: Object.entries(event.request.headers).find(([name]) => name.toLowerCase() === 'range')?.[1],
    initiator: event.initiator.type, data: [] };
  if (rangePolicy) Object.assign(row, { resourceType: event.type, frameId: event.frameId, loaderId: event.loaderId,
    initiatorFunctions: event.initiator.stack?.callFrames.map(frame => frame.functionName) });
  media.set(row.id, row);
  (proxy ? raw.requests : timeline ? raw.timelineRequests : raw.editorRequests).push(row);
});
cdp.on('Network.responseReceived', event => {
  const row = media.get(event.requestId);
  if (!row) return;
  row.headers = (event.timestamp - row.tick) * 1000;
  row.status = event.response.status;
  row.diskCache = event.response.fromDiskCache;
  if (continuity) row.fromServiceWorker = event.response.fromServiceWorker;
  row.contentRange = Object.entries(event.response.headers).find(([name]) => name.toLowerCase() === 'content-range')?.[1];
});
cdp.on('Network.requestServedFromCache', event => {
  const row = media.get(event.requestId);
  if (row) row.servedFromCache = true;
});
cdp.on('Network.dataReceived', event => {
  const row = media.get(event.requestId);
  if (row) row.data.push([(event.timestamp - row.tick) * 1000, event.dataLength, event.encodedDataLength]);
});
cdp.on('Network.loadingFinished', event => {
  const row = media.get(event.requestId);
  if (row) {
    row.end = (event.timestamp - row.tick) * 1000;
    row.wireBytes = event.encodedDataLength;
  }
});
cdp.on('Network.loadingFailed', event => {
  const row = media.get(event.requestId);
  if (row) {
    row.end = (event.timestamp - row.tick) * 1000;
    row.failure = event.errorText;
    row.cancelled = event.canceled;
  }
});
page.on('pageerror', error => raw.errors.push(String(error)));

if (continuity) await page.addInitScript(installPlaybackObserver);
if (rangePolicy || nativeContinuation) await page.addInitScript(installRangeObserver, { nativeAudit: nativeContinuation });
await page.addInitScript(({ m03, feedbackCheck, continuity, nativeContinuation }) => {
  let action;
  let newest;
  const seen = new WeakSet();
  let activated;
  const canvas = document.createElement('canvas');
  canvas.width = 854;
  canvas.height = 1;
  const probe = canvas.getContext('2d', { willReadFrequently: true });
  const clock = () => performance.timeOrigin + performance.now();
  const player = document.querySelector.bind(document, '[data-testid="preview-area"]');
  const active = document.querySelector.bind(document, '[data-testid="preview-media"]');
  const pathname = video => new URL(video.currentSrc || video.src, location.href).pathname;
  function event(type, video, extra) {
    if (!(action?.down || action?.start || (continuity && action?.armedAt)) || (action.done && !feedbackCheck)) return;
    action.events.push({ event: type, at: clock(), time: video.currentTime, state: video.readyState,
      pathname: pathname(video), preload: video.preload, ...window.s4MediaIdentity?.(video), ...extra });
  }
  const mediaTime = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, 'currentTime');
  Object.defineProperty(HTMLMediaElement.prototype, 'currentTime', {
    ...mediaTime,
    set(value) {
      if (this instanceof HTMLVideoElement) {
        event('currentTime write', this, { target: value });
        if (!nativeContinuation) window.s4RangeOperation?.(this, 'currentTime', value);
      }
      mediaTime.set.call(this, value);
    },
  });
  if (m03) {
    const prototype = HTMLMediaElement.prototype;
    const load = prototype.load;
    prototype.load = function () {
      if (this instanceof HTMLVideoElement) {
        event('media.load()', this);
        window.s4ContinuityLoad?.(this);
        if (!nativeContinuation) window.s4RangeOperation?.(this, 'load');
      }
      return load.call(this);
    };
  }
  if (feedbackCheck) {
    const prototype = HTMLVideoElement.prototype;
    const requestFrame = prototype.requestVideoFrameCallback;
    prototype.requestVideoFrameCallback = function (callback) {
      // The harness's named frame callback is already recorded by the normal observer.
      if (callback.name === 'frame') return requestFrame.call(this, callback);
      event('app frame registered', this, { callback: callback.name });
      return requestFrame.call(this, (now, metadata) => {
        event('app frame callback', this, { callback: callback.name, pts: metadata.mediaTime,
          displayMs: metadata.expectedDisplayTime, seeking: this.seeking, currentSrc: this.currentSrc });
        callback(now, metadata);
      });
    };
    const cancelFrame = prototype.cancelVideoFrameCallback;
    prototype.cancelVideoFrameCallback = function (id) {
      event('app frame cancelled', this, { id });
      return cancelFrame.call(this, id);
    };
  }
  const box = node => node?.getBoundingClientRect().toJSON();
  function visible(node) {
    if (!node || document.hidden) return false;
    const { x, y, width, height } = box(node);
    if (width <= 0 || height <= 0 || x + width <= 0 || x >= innerWidth || y + height <= 0 || y >= innerHeight) return false;
    const style = getComputedStyle(node);
    return style.display !== 'none' && style.visibility === 'visible' && Number(style.opacity) > 0;
  }
  function state() {
    return Array.from(player()?.querySelectorAll('video') ?? [], video => ({
      pathname: pathname(video), active: video === active(), visibility: visible(video),
      at: video.currentTime, ready: video.readyState, seeking: video.seeking,
      ...window.s4MediaIdentity?.(video),
      buffered: Array.from({ length: video.buffered.length }, (_, i) => [video.buffered.start(i), video.buffered.end(i)]),
    }));
  }
  function pixels(video) {
    probe.drawImage(video, 0, Math.floor(235 * video.videoHeight / 480), video.videoWidth, 1, 0, 0, 854, 1);
    const strip = probe.getImageData(0, 0, 854, 1).data;
    const levels = Array.from({ length: 13 }, (_, bit) => strip[(47 + bit * 61) * 4]);
    const code = levels.reduce((value, level, bit) => value + (level > 175 ? 2 ** bit : 0), 0);
    return { ident: code >> 10, frame: code & 1023, levels };
  }
  function attach() {
    const video = active();
    if (video && (video !== activated?.video || video.src !== activated.src)) {
      activated = { video, src: video.src };
      event('active source', video);
    }
    for (const video of player()?.querySelectorAll('video') ?? []) {
      if (seen.has(video)) continue;
      seen.add(video);
      function frame(timestamp, meta) {
        if (video === active()) {
          newest = { video, at: clock(), pts: Math.round(meta.mediaTime * 1e6),
            expectedAt: performance.timeOrigin + meta.expectedDisplayTime,
            presentedAt: performance.timeOrigin + meta.presentationTime,
            decodeMs: meta.processingDuration * 1000, callbackMs: timestamp };
        }
        if (video.isConnected) video.requestVideoFrameCallback(frame);
      }
      video.requestVideoFrameCallback(frame);
      for (const type of ['loadedmetadata', 'loadeddata', 'seeking', 'seeked', 'waiting', 'playing', 'abort', 'error', 'suspend',
        ...(continuity ? ['loadstart', 'emptied'] : [])]) {
        video.addEventListener(type, () => event(type, video));
      }
    }
  }
  new MutationObserver(records => {
    if (continuity) for (const { target, attributeName, oldValue } of records) {
      if (attributeName === 'src' && player()?.contains(target)) {
        const video = target.closest('video');
        if (video) event('src attribute', video, { oldValue, value: target.getAttribute('src') });
      }
    }
    attach();
  }).observe(document, { childList: true, subtree: true, attributes: true, attributeOldValue: continuity,
    attributeFilter: ['data-testid', 'src'] });
  for (const name of ['pointerdown', 'pointerup', 'click']) {
    document.addEventListener(name, () => {
      if (!action || action.start) return;
      if (name === 'pointerdown') {
        action.down = clock();
        if (m03) action.downBefore = state();
      }
      if (name !== action.event) return;
      action.start = clock();
      action.visibility = document.visibilityState;
      action.before = state();
    }, true);
  }
  function loading() {
    const area = player();
    if (!area) return [];
    const marks = Array.from(area.querySelectorAll('[role=status],[role=progressbar],[aria-live],[aria-busy=true]'),
      node => ({ visible: visible(node), text: node.textContent.trim().slice(0, 150), label: node.getAttribute('aria-label'),
        role: node.getAttribute('role'), busy: node.getAttribute('aria-busy') }));
    const explicit = (area.innerText.match(/[^\n]*(?:正在加载|加载中|正在缓冲|缓冲中|loading|buffering)[^\n]*/gi) || []);
    return [...marks.filter(mark => mark.visible), ...explicit];
  }
  function sample() {
    if (action?.start && !action.done && !document.hidden) {
      if (action.firstUpdateAt === undefined) {
        action.firstUpdateAt = clock();
        if (m03) action.waitingOnFirstUpdate = visible(player()?.querySelector('[data-testid="preview-seek-loading"]'));
      }
      const status = loading();
      if (JSON.stringify(status) !== action.lastNotice) {
        action.lastNotice = JSON.stringify(status);
        if (status.length || action.notices.length) action.notices.push({ at: clock(), status });
      }
      if (newest && newest !== action.lastFrame && newest.at >= action.start &&
          newest.video === active() && visible(newest.video) && newest.video.readyState >= 2 &&
          clock() >= newest.expectedAt) {
        const { video, ...frame } = newest;
        action.lastFrame = newest;
        const row = { ...frame, pathname: pathname(video), pixels: pixels(video), width: video.videoWidth,
          currentTime: video.currentTime, visibleAt: clock(), box: box(video) };
        action.lastVisible = row;
        action.visibleFrames.push({ at: row.visibleAt, ident: row.pixels.ident, frame: row.pixels.frame, pts: row.pts });
        if (row.pixels.ident === action.ident && row.pixels.frame === action.frame && row.pts === action.frame * 40000 &&
            row.pathname === action.pathname) {
          action.correct = row;
          action.done = true;
        }
      }
    }
    requestAnimationFrame(sample);
  }
  requestAnimationFrame(sample);
  window.s4CacheArm = spec => { action = { ...spec, notices: [], events: [], visibleFrames: [],
    ...(continuity ? { armedAt: clock(), armedMedia: state() } : {}) }; };
  window.s4CacheEvidence = () => {
    const { lastFrame, ...row } = action;
    return { ...row, atRead: clock(), after: state() };
  };
  window.s4Playback = () => {
    const video = active();
    if (!video) return null;
    const { totalVideoFrames, droppedVideoFrames } = video.getVideoPlaybackQuality();
    return { at: clock(), mediaTime: video.currentTime, pathname: pathname(video), visible: visible(video),
      paused: video.paused, totalVideoFrames, droppedVideoFrames,
      ...(m03 ? { pageVisibility: document.visibilityState, readyState: video.readyState,
        presented: newest?.video === video ? newest.pts : null } : {}) };
  };
}, { m03, feedbackCheck, continuity, nativeContinuation });

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
async function until(fn, timeout = 8000) {
  const end = performance.now() + timeout;
  do {
    const reply = await fn();
    if (reply) return reply;
    await sleep(35);
  } while (performance.now() < end);
  return null;
}
async function api(path) {
  const response = await context.request.get(origin + path);
  assert(response.ok(), path + ' ' + response.status());
  return await response.json();
}
const runName = 'S4 preview cache evidence';
const loadName = 'S4 concurrent synthetic export';
const slider = page.getByRole('slider', { name: '进度', exact: true });
const video = page.getByTestId('preview-media');
const project = name => api('/api/projects').then(data => data.projects.find(row => row.name === name));
const sourcePath = source => '/files/proxy/' + source.id + '_480.mp4';
const open = async (screen, name) => {
  await screen.getByText(name, { exact: true }).click();
  await screen.getByTestId('tab-cut').click();
};
async function list(screen) {
  await screen.getByRole('button', { name: '← 项目', exact: true }).click();
  await screen.getByPlaceholder('新项目名').waitFor();
}
async function fixtureEntry(source, ident) {
  const pathname = sourcePath(source);
  if (ident < 5) {
    const proxy = join(root, 'data', 'proxy', basename(source.proxy480));
    const [probe, hash] = await Promise.all([
      exec('ffprobe', ['-v', 'error', '-select_streams', 'v:0', '-show_entries',
        'packet=pts_time,pos,size,flags', '-of', 'json', proxy]),
      exec('sha256sum', [proxy]),
    ]);
    const packets = JSON.parse(probe.stdout).packets;
    await writeFile(join(root, 'packets-' + ident + '.json'), JSON.stringify({
      ident, pathname, proxySHA256: hash.stdout.split(' ')[0], packets,
    }));
  }
  return { id: source.id, ident, pathname };
}
async function setup(name, identifiers) {
  await page.getByPlaceholder('新项目名').fill(name);
  await page.getByRole('button', { name: '新建', exact: true }).click();
  await open(page, name);
  const { id } = await project(name);
  await page.getByTestId('tab-src').click();
  const entries = [];
  for (const ident of identifiers) {
    await page.locator('input[type=file]').first().setInputFiles(join(root, 'media', 's4-' + ident + '.mp4'));
    const source = await until(async () => {
      const response = await api('/api/projects/' + id + '/sources');
      return response.sources.find(row => !entries.some(old => old.id === row.id) && row.status === 'ready');
    }, 75000);
    assert(source?.proxy480, 'real import did not produce 480p for ' + ident);
    entries.push(await fixtureEntry(source, ident));
    await page.locator('.list-item').filter({ has: page.getByText(basename(source.path), { exact: true }) })
      .getByRole('button', { name: '追加到末尾' }).click();
  }
  const clips = (await api('/api/projects/' + id + '/clips')).clips;
  assert.deepEqual(clips.map(row => row.source_id), entries.map(row => row.id));
  await list(page);
  return { id, entries };
}
async function reuseSetup(name, identifiers) {
  const { id } = await project(name);
  const { sources } = await api('/api/projects/' + id + '/sources');
  const { clips } = await api('/api/projects/' + id + '/clips');
  assert.deepEqual(clips.map(clip => clip.source_id), identifiers);
  const entries = [];
  for (const ident of identifiers) {
    const source = sources.find(row => row.id === ident && row.status === 'ready');
    assert(source?.proxy480, `the synthetic fixture ${ident} is not ready`);
    entries.push(await fixtureEntry(source, ident));
  }
  return { id, entries };
}
function timeAt(ident, frame) {
  return (ident - 1) * 24 + frame / 25 + .017;
}
async function xAt(time) {
  const maximum = await until(async () => Number(await slider.getAttribute('aria-valuemax')));
  const box = await slider.boundingBox();
  assert(maximum && box);
  return { x: box.x + time * box.width / maximum, y: box.y + box.height / 2 };
}
async function drag(time) {
  const start = Number(await slider.getAttribute('aria-valuenow'));
  const a = await xAt(start);
  const b = await xAt(time);
  await page.mouse.move(a.x, a.y);
  await page.mouse.down();
  await page.mouse.move(b.x, b.y, { steps: 5 });
  await sleep(110);
  await page.mouse.up();
}
async function dragMidline(time) {
  const box = await page.getByLabel('时间线预览，显示片段色块、缩略图、波形与播放头').boundingBox();
  const current = Number(await slider.getAttribute('aria-valuenow'));
  assert(box && Number.isFinite(current));
  const delta = Math.round((current - time) * 60); // Default timeline scale in pixels per second.
  assert(Math.abs(delta) > 10 && Math.abs(delta) < box.width - 20);
  const x = Math.round(box.x + (box.width - delta) / 2);
  const y = Math.round(box.y + box.height / 4);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + delta, y, { steps: 5 });
  await sleep(110);
  await page.mouse.up();
}
let run, load, worker;
async function status() {
  const { export_id, status, progress } = await api('/api/projects/' + load.id + '/export');
  return { at: Date.now(), id: export_id, status, progress };
}
async function ensureWork() {
  const previous = await status();
  if (['pending', 'running'].includes(previous.status)) {
    return assertRunning();
  }
  await worker.getByLabel('分辨率').selectOption('custom');
  await worker.getByLabel('短边像素').fill('2160');
  await worker.getByLabel('编码').selectOption('libx264');
  await worker.getByRole('button', { name: '开始导出', exact: true }).click();
  const started = await assertRunning();
  raw.jobs.push(started);
  return started;
}
async function assertRunning() {
  const running = await until(async () => {
    const job = await status();
    return job.status === 'running' && job;
  }, 10000);
  assert(running, 'concurrent user export did not become active');
  await page.bringToFront();
  return running;
}
async function checkpoint() {
  await writeFile(join(root, 'observations.json'), JSON.stringify(raw));
}
async function observe(spec, input) {
  const row = { ...spec, beforeJob: spec.load === 'export' ? await ensureWork() : await status() };
  raw.rows.push(row);
  await page.evaluate(spec => window.s4CacheArm(spec), spec);
  await input();
  await until(() => page.evaluate(() => Boolean(window.s4CacheEvidence().correct)), deadlineMs);
  row.observation = await page.evaluate(async () => {
    const chosen = window.s4CacheEvidence();
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    return { ...chosen, noticeAfterPresentation: Boolean(document.querySelector('[data-testid="preview-seek-loading"]')) };
  });
  row.afterJob = await status();
  row.sliderTime = await slider.getAttribute('aria-valuenow');
  console.log(JSON.stringify({ kind: spec.kind, load: spec.load, pair: spec.pair, ident: spec.ident, frame: spec.frame,
    ms: row.observation.correct && +(row.observation.correct.visibleAt - row.observation.start).toFixed(1),
    last: row.observation.lastVisible?.pixels, note: row.observation.notices.length,
    latest: row.sliderTime, job: row.afterJob.status }));
  return row;
}
async function shot(name, row) {
  if (!row.observation.correct) return;
  const file = name + '.png';
  await page.screenshot({ path: join(root, file), scale: 'css', timeout: 5000 });
  raw.screenshots.push({ file, expected: [row.ident, row.frame], box: row.observation.correct.box });
}
async function play(loadLabel, base) {
  if (loadLabel === 'export') await ensureWork();
  const row = { load: loadLabel, beforeJob: await status() };
  raw.playback.push(row);
  await page.getByRole('button', { name: '播放', exact: true }).click();
  const start = await until(async () => {
    const current = await page.evaluate(() => window.s4Playback());
    return current && !current.paused && current.totalVideoFrames > 3 && current;
  }, 5000);
  row.start = start;
  if (m03) {
    row.ident = base;
    row.complexity = base === 1 ? 'moving' : 'textured';
    row.samples = [];
    if (start) {
      const stop = performance.now() + 2700;
      do {
        await sleep(Math.min(200, Math.max(0, stop - performance.now())));
        row.samples.push(await page.evaluate(() => window.s4Playback()));
      } while (performance.now() < stop);
    }
  } else if (start) await sleep(2700);
  row.finish = await page.evaluate(() => window.s4Playback());
  row.afterJob = await status();
  await page.getByRole('button', { name: '暂停', exact: true }).click();
}
const workerIdentity = () => page.evaluate(() => navigator.serviceWorker.controller?.scriptURL ?? null);

async function throttleWorker(scriptURL) {
  const session = await browser.newBrowserCDPSession();
  const target = await until(async () => {
    const { targetInfos } = await session.send('Target.getTargets');
    return targetInfos.find(info => info.type === 'service_worker' && info.url === scriptURL);
  }, 3000);
  assert(target, 'the controlling Worker has no DevTools target');
  const { sessionId } = await session.send('Target.attachToTarget', { targetId: target.targetId, flatten: false });
  // The page session shapes page traffic. NetworkOnly fetches are issued from the Worker target.
  let sequence = 0;
  function command(method, params) {
    const id = ++sequence;
    return new Promise((resolve, reject) => {
      const settle = error => {
        clearTimeout(timer);
        session.off('Target.receivedMessageFromTarget', receive);
        if (error) reject(error);
        else resolve();
      };
      const receive = event => {
        if (event.sessionId !== sessionId) return;
        const response = JSON.parse(event.message);
        if (response.id === id) settle(response.error && new Error(`${method}: ${response.error.message}`));
      };
      const timer = setTimeout(() => settle(new Error(`${method} did not reply on the Worker target`)), 3000);
      session.on('Target.receivedMessageFromTarget', receive);
      session.send('Target.sendMessageToTarget', { sessionId, message: JSON.stringify({ id, method, params }) }).catch(settle);
    });
  }
  await command('Network.enable', {});
  await command('Network.emulateNetworkConditions', profile);
  return { scriptURL, profile, targetType: target.type };
}

async function sampleExposure(probe, done) {
  let finished = false;
  const end = done.then(() => { finished = true; }, () => { finished = true; });
  const samples = [];
  while (!finished) {
    const sample = await probe.sample();
    samples.push(sample);
    await Promise.race([end, sleep(Math.max(0, cpuPlan.exposureIntervalMs - sample.costMs))]);
  }
  return samples;
}

async function playContinuity(loadLabel, base, repeat, anchor, experiment) {
  const beforeJob = loadLabel === 'export' ? await ensureWork() : await status();
  const row = { load: loadLabel, ident: base, repeat, expectedPath: anchor.pathname,
    complexity: base === 1 ? 'moving' : 'textured', beforeJob, workerBefore: await workerIdentity() };
  if (experiment) {
    row.arm = experiment.arm;
    row.exportCpu = { encoder: experiment.encoder, pinned: experiment.pinned, clockTicks: experiment.clockTicks,
      before: await encoderSnapshot(experiment.encoder, experiment.server) };
  }
  raw.playback.push(row);
  if (!anchor.observation.correct) row.setupIssue = 'anchor-unverified';
  const budget = experiment ? { ...playbackBudget, exposure: true, exposureMaxCostMs: cpuPlan.exposureMaxCostMs } : playbackBudget;
  await page.evaluate(budget => window.s4ContinuityArm(budget), budget);
  try {
    await page.getByRole('button', { name: '播放', exact: true }).click({ timeout: playbackBudget.startupMs });
  } catch (error) {
    row.setupIssue = 'play-click-failed';
    row.setupError = String(error);
  }
  const done = page.evaluate(() => window.s4ContinuityResult());
  if (experiment) {
    row.exposure = { initial: experiment.probe.initial, expected: experiment.probe.expected,
      before: experiment.before, samples: await sampleExposure(experiment.probe, done) };
  }
  row.continuity = await done;
  if (experiment) row.exportCpu.after = await encoderSnapshot(experiment.encoder, experiment.server);
  row.workerAfter = await workerIdentity();
  row.afterJob = await status();
  const pause = page.getByRole('button', { name: '暂停', exact: true });
  if (await pause.isVisible()) await pause.click();
  console.log(JSON.stringify({ kind: 'continuity', load: loadLabel, base, repeat,
    start: Boolean(row.continuity.start), samples: row.continuity.samples.length,
    presentations: row.continuity.frames.length, worker: row.workerAfter }));
  await checkpoint();
}

async function calibrateContinuity() {
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
  // Use an authenticated, uncached Range on the same dynamic route as the player.
  const calibrationPath = run.entries[3].pathname;
  raw.mediaCalibration = await page.evaluate(async path => {
    const at = performance.timeOrigin + performance.now();
    const response = await fetch(path, { cache: 'no-store', headers: { Range: 'bytes=0-65535' } });
    const bytes = (await response.arrayBuffer()).byteLength;
    return { path, at, ms: performance.timeOrigin + performance.now() - at, bytes,
      status: response.status, range: response.headers.get('content-range') };
  }, calibrationPath);
  raw.workerCalibration = await workerIdentity();
  await checkpoint();
}

async function dragForRangePolicy(gesture) {
  const current = Number(await slider.getAttribute('aria-valuenow'));
  const stages = [gesture.via, gesture.target].filter(Boolean).map(time => timeAt(...time));
  let initial, points;
  if (gesture.surface === 'slider') {
    initial = await xAt(current);
    points = await Promise.all(stages.map(xAt));
  } else {
    const box = await page.getByLabel('时间线预览，显示片段色块、缩略图、波形与播放头').boundingBox();
    assert(box);
    const offsets = stages.map(time => Math.round((current - time) * 60));
    if (gesture.firstDx) offsets.unshift(gesture.firstDx);
    const left = Math.min(0, ...offsets);
    const right = Math.max(0, ...offsets);
    assert(right - left < box.width - 20);
    initial = { x: Math.round(box.x + (box.width - right - left) / 2), y: Math.round(box.y + box.height / 4) };
    points = offsets.map(offset => ({ x: initial.x + offset, y: initial.y }));
  }
  await page.mouse.move(initial.x, initial.y);
  await page.evaluate(name => window.s4RangeArm(name), gesture.name);
  await page.mouse.down();
  for (const [index, point] of points.entries()) {
    const first = index === 0 && Boolean(gesture.firstDx);
    await page.mouse.move(point.x, point.y, { steps: first ? 1 : 5 });
    await sleep(first ? raw.midlineFirstHoldMs : raw.pointerHoldMs);
  }
  await page.mouse.up();
}

async function checkRangePolicy(spec) {
  await calibrateContinuity();
  assert.equal(raw.mediaCalibration.status, 206);
  assert.equal(raw.mediaCalibration.bytes, 65536);
  assert(raw.mediaCalibration.ms >= 400);
  assert.equal(raw.workerCalibration, raw.workerStartup);
  for (const gesture of raw.rangePlan) {
    await open(page, runName);
    await observe(spec(...gesture.anchor, { kind: 'range-anchor', gesture: gesture.name, load: 'idle' }),
      () => drag(timeAt(...gesture.anchor)));
    await observe(spec(...gesture.target, { kind: 'range-gesture', gesture: gesture.name, load: 'idle' }),
      () => dragForRangePolicy(gesture));
    await sleep(raw.quietAfterReleaseMs);
    raw.rangeTrace = await page.evaluate(() => window.s4RangeEvidence());
    await checkpoint();
    if (gesture !== raw.rangePlan.at(-1)) await list(page);
  }
}

async function checkNativeContinuation(spec) {
  assert(defaultWorker, 'this diagnostic requires the default Worker');
  await calibrateContinuity();
  assert.equal(raw.mediaCalibration.status, 206);
  assert.equal(raw.mediaCalibration.bytes, 65536);
  assert(raw.mediaCalibration.ms >= 400);
  assert.equal(raw.workerCalibration, raw.workerStartup);
  const path = run.entries[0].pathname;
  nativeTrace.path = path;
  await open(page, runName);
  await page.waitForFunction(path => {
    const video = document.querySelector('[data-testid="preview-media"]');
    const playback = window.s4Playback();
    return video?.currentSrc.endsWith(path) && video.paused && !video.seeking && playback?.visible &&
      playback.readyState >= 2 && playback.presented !== null &&
      Math.abs(playback.presented / 1e6 - playback.mediaTime) <= 0.04;
  }, path, { timeout: 12000 });
  await sleep(500);
  const start = Number(await slider.getAttribute('aria-valuenow'));
  nativeTrace.anchor = { sliderTime: start, video: await page.evaluate(() => window.s4Playback()) };
  assert(start >= 0 && start < 24);
  const a = await xAt(start);
  const b = await xAt(timeAt(1, 477));
  nativeTrace.backend.before = await activeBackendNode(cdp);
  await observe(spec(1, 477, { kind: 'native-continuation', load: 'idle' }), async () => {
    await page.mouse.move(a.x, a.y);
    await page.evaluate(() => window.s4RangeArm('product'));
    await page.mouse.down();
    await page.mouse.move(b.x, b.y, { steps: 5 });
    await sleep(holdMs);
    await page.mouse.up();
  });
  nativeTrace.backend.after = await activeBackendNode(cdp);
  await sleep(400);
  nativeTrace.workerAfter = await workerIdentity();
}

async function checkExportCpu(spec) {
  await calibrateContinuity();
  const server = Number(process.env.S4_CACHE_SERVER_PID);
  const clockTicks = await clockTicksPerSecond();
  let attempted = 0;
  if (process.env.S4_CPU_CONTINUATION) {
    const input = await readFile(process.env.S4_CPU_CONTINUATION);
    const previous = JSON.parse(input);
    assert.deepEqual(previous.cpuPlan, cpuPlan);
    assert.deepEqual(previous.profile, profile);
    assert(previous.playback.length > 0 && previous.playback.length < cpuPlan.arms.length);
    assert(previous.playback.every((row, index) => row.continuity?.done && row.repeat === index && row.arm === cpuPlan.arms[index]));
    attempted = previous.playback.length;
    raw.continuation = { attempted, previousTraceSHA256: createHash('sha256').update(input).digest('hex') };
    await checkpoint();
  }
  for (const [repeat, arm] of cpuPlan.arms.entries()) {
    if (repeat < attempted) continue;
    await open(page, runName);
    const anchor = await observe(spec(3, 80, { kind: 'play-anchor', load: 'idle', repeat }), () => drag(timeAt(3, 80)));
    // Stationary proof only. Neither PNG capture nor canvas pixel reading runs during playback.
    await shot(`attempt-${repeat + 1}-before`, anchor);
    const probe = await prepareExposure(page, cdp);
    const before = await probe.sample(true);
    const started = await ensureWork();
    const encoder = await until(() => findSyntheticEncoder(server, root, started.id), cpuPlan.encoderWaitMs);
    if (!encoder) {
      raw.playback.push({ load: 'export', complexity: 'textured', repeat, arm, beforeJob: started, setupIssue: 'encoder-not-found' });
      await checkpoint();
      throw new Error('synthetic export encoder could not be identified');
    }
    const detected = Date.now();
    await sleep(750); // Encoder starts at its normal affinity in both arms.
    const pinned = arm === 'one-cpu' ? await restrictEncoder(encoder, server) : null;
    await sleep(Math.max(0, detected + cpuPlan.settleMs - Date.now()));
    await playContinuity('export', 3, repeat, anchor, { arm, server, encoder, pinned, clockTicks, probe, before });
    await worker.getByRole('button', { name: '取消当前导出任务，当前进度将丢失', exact: true }).click();
    await worker.getByRole('button', { name: '确认取消导出，当前进度将丢失', exact: true }).click();
    const done = await until(async () => {
      const job = await status();
      return job.id === started.id && !['pending', 'running'].includes(job.status) &&
        !(await encoderSnapshot(encoder, server)) && job;
    }, 10000);
    raw.playback.at(-1).cancelledJob = done;
    await checkpoint();
    assert(done, 'synthetic export was not stopped before the next trial');
    await list(page);
  }
}

async function checkContinuity(spec) {
  await calibrateContinuity();
  for (const loadLabel of ['idle', 'export']) {
    for (const base of [1, 3]) {
      for (let repeat = 0; repeat < playbackBudget.repeats; repeat++) {
        await open(page, runName);
        const anchor = await observe(spec(base, 80, { kind: 'play-anchor', load: loadLabel, repeat }),
          () => drag(timeAt(base, 80)));
        await playContinuity(loadLabel, base, repeat, anchor);
        await list(page);
      }
    }
  }
  for (const [gesture, scrub] of [['progress-slider', drag], ['midline', dragMidline]]) {
    await open(page, runName);
    const prepare = await observe(spec(1, 533, { kind: 'range-prepare', gesture, control: 'progress-slider', load: 'export' }),
      () => drag(timeAt(1, 533)));
    const cold = await observe(spec(2, 83, { kind: 'cold-candidate', complexity: 'moving', gesture, load: 'export',
      anchorSettled: Boolean(prepare.observation.correct) }), () => scrub(timeAt(2, 83)));
    await shot(gesture + '-cold', cold);
    const warm = await observe(spec(1, 538, { kind: 'warm-candidate', complexity: 'moving', gesture, load: 'export' }),
      () => scrub(timeAt(1, 538)));
    await shot(gesture + '-warm', warm);
    await list(page);

    await open(page, runName);
    await observe(spec(1, 533, { kind: 'range-prepare-replacement', gesture, control: 'progress-slider', load: 'export' }),
      () => drag(timeAt(1, 533)));
    const first = spec(2, 97, { kind: 'range-pending', gesture, load: 'export' });
    const pendingRow = { ...first, beforeJob: await status() };
    raw.rows.push(pendingRow);
    await page.evaluate(spec => window.s4CacheArm(spec), first);
    await scrub(timeAt(2, 97));
    const notice = page.getByTestId('preview-seek-loading');
    const waiting = Boolean(await until(() => notice.isVisible(), 1000));
    const pending = await page.evaluate(() => window.s4CacheEvidence());
    pendingRow.observation = pending;
    pendingRow.afterJob = await status();
    const latest = await observe(spec(1, 557, { kind: 'guard-replacement', gesture, load: 'export' }),
      () => scrub(timeAt(1, 557)));
    raw.guards.push({ gesture, pending: waiting && !pending.correct, first: pending,
      staleTargetVisible: latest.observation.visibleFrames.some(frame => frame.ident === first.ident && frame.frame === first.frame) });
    await checkpoint();
    await list(page);
  }
}

async function checkFeedback(spec) {
  for (const sample of [0, 1, 2, 3]) {
    await open(page, runName);
    const anchor = sample === 3 ? 67 : 53;
    await observe(spec(1, anchor, { kind: 'anchor', load: 'idle', sample }), () => drag(timeAt(1, anchor)));
    const target = anchor + 150;
    const row = await observe(spec(1, target, { kind: 'cold-candidate', load: 'idle', pair: 'same',
      sample, complexity: 'moving' }), () => dragMidline(timeAt(1, target)));
    await shot('feedback-' + sample, row);
    await sleep(1250);
    row.settled = await page.evaluate(() => ({ ...window.s4CacheEvidence(),
      notice: Boolean(document.querySelector('[data-testid="preview-seek-loading"]')) }));
    await checkpoint();
    await list(page);
  }
}
try {
  await page.goto(origin);
  if (continuity) {
    if (defaultWorker) await page.waitForFunction(() => Boolean(navigator.serviceWorker.controller), null, { timeout: 12000 });
    raw.workerStartup = await workerIdentity();
    assert.equal(Boolean(raw.workerStartup), defaultWorker);
  }
  await page.getByPlaceholder('用户名').fill('s3');
  await page.getByPlaceholder('密码').fill('s3-local-test');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  const prepareProject = (cpuDiagnostic || rangePolicy || nativeContinuation) && process.env.S4_CACHE_SEEDED_FROM ? reuseSetup : setup;
  if (prepareProject === reuseSetup) {
    await page.getByPlaceholder('新项目名').waitFor();
    raw.fixturePreparation = 'copy-of-ready-synthetic-projects';
  }
  run = await prepareProject(runName, [1, 2, 3, 4]);
  load = feedbackCheck ? run : await prepareProject(loadName, [5]);
  raw.fixture = run.entries;
  if (!feedbackCheck && !rangePolicy && !nativeContinuation) {
    worker = await context.newPage();
    await worker.goto(origin);
    await open(worker, loadName);
    await worker.getByTestId('tab-export').click();
  }
  await page.bringToFront();
  await cdp.send('Network.emulateNetworkConditions', profile);
  if (defaultWorker) raw.workerThrottle = await throttleWorker(await workerIdentity());
  const data = await page.evaluate(async () => {
    const start = performance.now();
    const response = await fetch('/__s4_calibration.bin', { cache: 'no-store' });
    return { bytes: (await response.arrayBuffer()).byteLength, ms: performance.now() - start,
      rtt: navigator.connection?.rtt, downlink: navigator.connection?.downlink };
  });
  raw.calibration = data;
  assert.equal(data.bytes, 65536);
  const spec = (ident, frame, extra) => ({ event: 'pointerup', ident, frame, pathname: run.entries[ident - 1].pathname, ...extra });
  const scrub = midline ? dragMidline : drag;
  if (nativeContinuation) await checkNativeContinuation(spec);
  else if (rangePolicy) await checkRangePolicy(spec);
  else if (cpuDiagnostic) await checkExportCpu(spec);
  else if (continuity) await checkContinuity(spec);
  if (feedbackCheck) {
    await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
    await checkFeedback(spec);
  }
  for (const loadLabel of feedbackCheck || continuity ? [] : ['idle', 'export']) {
    await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
    if (m03) {
      await open(page, runName);
    } else {
      const first = await observe(spec(1, 89, { event: 'click', kind: 'cold-open', load: loadLabel }),
        () => page.getByText(runName, { exact: true }).click());
      await page.getByTestId('tab-cut').click();
      await shot(loadLabel + '-open', first);
    }
    await checkpoint();
    let firstPair = true;
    for (const base of diagnostic ? [1] : [1, 3]) {
      for (const pair of diagnostic ? ['same'] : ['same', 'cross']) {
        for (let sample = 0; sample < (diagnostic || midline ? 2 : 4); sample++) {
          if (!firstPair) {
            await list(page);
            await open(page, runName);
          }
          firstPair = false;
          const ident = pair === 'same' ? base : base + 1;
          // Settle a natural anchor. The cold target is remote in the source, never preloaded by the harness.
          const anchor = (midline && pair === 'cross' ? 533 : 53) + 14 * sample;
          const anchorRow = await observe(spec(base, anchor, { kind: 'anchor', load: loadLabel, pair, sample }),
            () => drag(timeAt(base, anchor)));
          const target = midline ? anchor + 150 - (pair === 'cross' ? 600 : 0) :
            (pair === 'same' ? 477 : 445) + sample * 28;
          const cold = await observe(spec(ident, target, { kind: 'cold-candidate', load: loadLabel, pair, sample,
            complexity: base === 1 ? 'moving' : 'textured', anchorSettled: Boolean(anchorRow.observation.correct) }),
          () => scrub(timeAt(ident, target)));
          if (sample === 0) await shot(loadLabel + '-' + ident + '-' + pair, cold);
          const warmFrame = (pair === 'same' ? target : anchor) + (midline ? 5 : 2);
          const warm = await observe(spec(base, warmFrame, { kind: 'warm-candidate', load: loadLabel, pair, sample,
            complexity: base === 1 ? 'moving' : 'textured' }), () => scrub(timeAt(base, warmFrame)));
          if (m03 && sample === 0) await shot(loadLabel + '-' + ident + '-' + pair + '-warm', warm);
          await checkpoint();
        }
      }
      if (!midline) {
        const playback = await observe(spec(base, 80, { kind: 'play-anchor', load: loadLabel }),
          () => drag(timeAt(base, 80)));
        if (playback.observation.correct) await play(loadLabel, base);
      }
      await checkpoint();
    }
    if (feedback) {
      await list(page);
      const opened = await observe(spec(1, 89, { event: 'click', kind: 'preload-probe-open', load: loadLabel }),
        () => page.getByText(runName, { exact: true }).click());
      await page.getByTestId('tab-cut').click();
      await shot(loadLabel + '-preload-probe-open', opened);
      await observe(spec(1, 53, { kind: 'preload-probe-anchor', load: loadLabel }), () => drag(timeAt(1, 53)));
      await page.evaluate(() => {
        const slider = document.querySelector('[role=slider][aria-label="进度"]');
        slider.addEventListener('pointerdown', () => {
          const media = document.querySelector('[data-testid="preview-media"]');
          media.preload = 'none';
          slider.addEventListener('pointerup', () => { media.preload = 'auto'; }, { capture: true, once: true });
        }, { capture: true, once: true });
      });
      await observe(spec(1, 477, { kind: 'preload-probe', load: loadLabel }), () => drag(timeAt(1, 477)));
      await checkpoint();
    }
    await list(page);
  }
  if (!continuity && (feedback || (m03 && !midline))) {
    const notice = page.getByTestId('preview-seek-loading');
    await open(page, runName);
    const first = spec(4, 529, { kind: 'guard-replaced', load: 'export' });
    await page.evaluate(target => window.s4CacheArm(target), first);
    await drag(timeAt(4, 529));
    await notice.waitFor({ timeout: deadlineMs });
    const replaced = await page.evaluate(() => window.s4CacheEvidence());
    raw.guards.push({ kind: 'replacement-start', pending: !replaced.correct, first: replaced });
    const replacement = await observe(spec(2, 501, { kind: 'guard-replacement', load: 'export' }), () => drag(timeAt(2, 501)));
    assert(raw.guards[0].pending && replacement.observation.correct && !replacement.observation.noticeAfterPresentation);
    assert(!replacement.observation.visibleFrames.some(frame => frame.ident === 4 && frame.frame === 529));
    const cancelledTarget = spec(3, 477, { kind: 'guard-cancelled', load: 'export' });
    await page.evaluate(target => window.s4CacheArm(target), cancelledTarget);
    await drag(timeAt(3, 477));
    await notice.waitFor({ timeout: deadlineMs });
    const pending = await page.evaluate(() => window.s4CacheEvidence());
    await page.getByTestId('tab-src').click();
    const afterExit = await notice.count();
    await page.getByTestId('tab-cut').click();
    const afterReturn = await notice.count();
    raw.guards.push({ kind: 'tab-cancellation', pending: !pending.correct, before: pending, afterExit, afterReturn });
    assert(!pending.correct && afterExit === 0 && afterReturn === 0);
    await checkpoint();
  }
  raw.finalJob = await status();
} catch (error) {
  raw.errors.push(error.stack);
  console.error(error);
  process.exitCode = 1;
} finally {
  if (rangePolicy) raw.rangeTrace = await page.evaluate(() => window.s4RangeEvidence()).catch(() => raw.rangeTrace);
  if (nativeContinuation) {
    nativeTrace.dom = await page.evaluate(() => window.s4RangeEvidence()).catch(() => null);
  } else {
    await checkpoint();
  }
  await browser.close();
  if (gateway) {
    await gateway.close();
    await checkpoint();
  }
}
