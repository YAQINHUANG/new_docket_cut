import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { now, weakNetwork } from './continuation-probe.mjs';
import { calibrationPath, markerKey, observeRequests, startLatchObserver, staticPath, witnessHeader } from './drag-latch-network.mjs';
import { createHoldRecorder } from './drag-latch-pointer.mjs';
import { captureComposite, frameCode } from './drag-latch-composite.mjs';
import { calibrationBytes, channels, classifySealed, closeAndSeal, completedMarker, holdMs, settleMs,
  verifyGesture } from './drag-latch-result.mjs';
import { installRangeObserver } from './range-observer.mjs';

const projectName = 'S4 preview cache evidence';
const lowPath = '/files/proxy/1_480.mp4';
const defaultPath = '/files/proxy/1.mp4';
const target = { source: 1, frame: 477, pts: 19080000, path: defaultPath };
const targetSec = 477 / 25 + .017;
const timeout = 8000;
const fastReport = { offline: false, latency: 50, downloadThroughput: 1200 * 1024,
  uploadThroughput: 640 * 1024, connectionType: 'ethernet' };
const { offline, ...transport } = weakNetwork;
const shaping = { offline, matchedNetworkConditions: [{ urlPattern: '', ...transport }] };

function observe(createHoldRecorder, frameCode) {
  const selector = 'video[data-testid="preview-media"]';
  const current = () => document.querySelector(selector);
  const stamp = () => {
    const mono = performance.now();
    return { mono, at: performance.timeOrigin + mono };
  };
  const connection = navigator.connection;
  function link() {
    const { effectiveType, rtt, downlink, saveData } = connection ?? {};
    // Chromium 会对真实报告做取整和扰动。按固定弱网条件校验该报告。
    const fourG = effectiveType === '4g' && !saveData;
    return { effectiveType, rtt, downlink, saveData,
      weak: fourG && rtt >= 200 && downlink > 0 && downlink <= 3,
      fast: fourG && rtt > 0 && rtt < 200 && downlink > 3 };
  }
  const links = [];
  const hold = createHoldRecorder();
  let owner;
  connection?.addEventListener('change', () => links.push({ ...stamp(), ...link() }));
  for (const type of ['pointerdown', 'gotpointercapture', 'pointerup', 'pointercancel', 'lostpointercapture']) {
    document.addEventListener(type, e => {
      const slider = e.target instanceof Element && e.target.closest('[role="slider"][aria-label="进度"]');
      if (!owner && type === 'pointerdown' && e.isTrusted && slider) owner = { element: slider, id: e.pointerId };
      if (!owner || e.pointerId !== owner.id) return;
      hold.record({ type, ...stamp(), id: e.pointerId, input: e.pointerType, trusted: e.isTrusted,
        visibility: document.visibilityState, link: link(), onSlider: slider === owner.element,
        captured: owner.element.hasPointerCapture(e.pointerId) }, slider === owner.element, window.s4RangeSnapshot);
    }, true);
  }
  const canvas = document.createElement('canvas');
  canvas.width = 854;
  canvas.height = 1;
  const pixels = canvas.getContext('2d', { willReadFrequently: true });
  const seen = new WeakSet();
  let latest;
  function visible(video) {
    const { x, y, width, height } = video.getBoundingClientRect();
    return !document.hidden && width > 0 && height > 0 && x + width > 0 && y + height > 0 &&
      x < innerWidth && y < innerHeight && video.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  }
  function videoCode(video) {
    // 合成素材在这一行编码了源 ID 和帧号。
    pixels.drawImage(video, 0, Math.floor(235 * video.videoHeight / 480), video.videoWidth, 1, 0, 0, 854, 1);
    const strip = pixels.getImageData(0, 0, 854, 1).data;
    return frameCode(Array.from({ length: 13 }, (_, bit) => strip[(47 + bit * 61) * 4]));
  }
  function attach() {
    const video = current();
    if (!video || seen.has(video)) return;
    seen.add(video);
    function presented(_time, frame) {
      if (!video.isConnected) return;
      if (video === current() && visible(video) && video.videoWidth) {
        latest = { video, ...stamp(), displayAt: frame.expectedDisplayTime,
          path: new URL(video.currentSrc).pathname, ...videoCode(video),
          pts: Math.round(frame.mediaTime * 1e6) };
      }
      video.requestVideoFrameCallback(presented);
    }
    video.requestVideoFrameCallback(presented);
  }
  new MutationObserver(attach).observe(document, { childList: true, subtree: true,
    attributes: true, attributeFilter: ['data-testid'] });
  window.s4DragLatch = {
    read: () => ({ ...stamp(), ...hold.read(), links, link: link(), foreground: !document.hidden,
      captured: Boolean(owner?.element.isConnected && owner.element.hasPointerCapture(owner.id)) }),
    frame: () => {
      const video = current();
      const sampledAt = performance.now();
      if (!latest || latest.video !== video || !visible(video) || video.readyState < 2 || video.seeking ||
          sampledAt < latest.displayAt || new URL(video.currentSrc).pathname !== latest.path) return null;
      const { video: _, ...frame } = latest;
      const pixelsNow = videoCode(video);
      if (pixelsNow.source !== frame.source || pixelsNow.frame !== frame.frame) return null;
      const view = { rect: video.getBoundingClientRect().toJSON(), videoHeight: video.videoHeight };
      return { ...frame, sampledAt, visible: true, mediaTime: video.currentTime, paused: video.paused,
        view, active: window.s4RangeSnapshot() };
    },
  };
}

async function shapeWorker(browser, scriptURL, origin, rows, witness) {
  const cdp = await browser.newBrowserCDPSession();
  const { targetInfos } = await cdp.send('Target.getTargets');
  const targets = targetInfos.filter(row => row.type === 'service_worker' && row.url === scriptURL);
  assert.equal(targets.length, 1, '默认 Worker target 缺失或不唯一');
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId: targets[0].targetId, flatten: false });
  function receive(callback) {
    const listener = message => { if (message.sessionId === sessionId) callback(JSON.parse(message.message)); };
    cdp.on('Target.receivedMessageFromTarget', listener);
    return () => cdp.off('Target.receivedMessageFromTarget', listener);
  }
  let id = 0;
  function send(method, params = {}) {
    const commandId = ++id;
    return new Promise((resolve, reject) => {
      const stop = receive(response => {
        if (response.id === commandId) finish(response.error && new Error(response.error.message), response.result);
      });
      const timer = setTimeout(() => finish(new Error(`${method} · Worker CDP 超时`)), 3000);
      function finish(error, result) {
        clearTimeout(timer);
        stop();
        if (error) reject(error);
        else resolve(result);
      }
      cdp.send('Target.sendMessageToTarget', { sessionId, message: JSON.stringify({ id: commandId, method, params }) })
        .catch(finish);
    });
  }
  observeRequests((event, cb) => receive(message => {
    if (event === message.method) cb(message.params);
  }), origin, rows);
  await send('Network.enable');
  const { ruleIds } = await send('Network.emulateNetworkConditionsByRule', shaping);
  // 只在隔离代理记录 Worker 见证，转发给产品时去除此头。
  await send('Network.setExtraHTTPHeaders', { headers: { [witnessHeader]: witness } });
  return { scriptURL, ruleIds, drain: () => send('Runtime.evaluate', { expression: '0' }) };
}

async function runCase(browser, gateway, name, row, trace, witness) {
  const touch = name === 'touch-cancel';
  const { origin } = gateway;
  const context = await browser.newContext({ viewport: { width: 1050, height: 1140 }, hasTouch: touch });
  let page;
  row.status = 'GUARD_FAILED';
  try {
    await context.addInitScript(installRangeObserver, { nativeAudit: true, externalGesture: true });
    await context.addInitScript({ content: '(' + observe.toString() + ')(' + createHoldRecorder.toString() + ',' +
      frameCode.toString() + ');' });
    page = await context.newPage();
    page.setDefaultTimeout(timeout);
    const cdp = await context.newCDPSession(page);
    await cdp.send('Network.enable');
    observeRequests((event, cb) => cdp.on(event, cb), origin, trace.page);
    await page.goto(origin);
    await page.bringToFront();
    const workerURL = () => page.evaluate(() => navigator.serviceWorker.controller?.scriptURL ?? null);
    await page.waitForFunction(() => navigator.serviceWorker.controller?.scriptURL);
    const scriptURL = await workerURL();
    assert.equal(scriptURL, origin + '/sw.js');
    row.status = 'FIXTURE_FAILED';
    await page.getByPlaceholder('用户名').fill('s3');
    await page.getByPlaceholder('密码').fill(process.env.S4_CACHE_TEST_PASSWORD);
    await page.getByRole('button', { name: '登录', exact: true }).press('Enter');
    const project = page.getByText(projectName, { exact: true });
    await project.waitFor();

    row.status = 'GUARD_FAILED';
    const { ruleIds } = await cdp.send('Network.emulateNetworkConditionsByRule', shaping);
    const worker = await shapeWorker(browser, scriptURL, origin, trace.worker, witness);
    await cdp.send('Network.setCacheDisabled', { cacheDisabled: true });
    await cdp.send('Network.overrideNetworkState', weakNetwork);
    async function calibrate(path, marker) {
      return page.evaluate(async ({ path, range }) => {
        const start = performance.now();
        const response = await fetch(path, { cache: 'no-store', headers: range ? { Range: range } : {} });
        const bytes = (await response.arrayBuffer()).byteLength;
        return { status: response.status, range: response.headers.get('content-range'), bytes, ms: performance.now() - start };
      }, { path: marker ? path + '?' + markerKey + '=' + marker : path, range: marker && 'bytes=0-65535' });
    }
    async function waitForMarker(marker) {
      const deadline = performance.now() + timeout;
      while (!channels.every(name => completedMarker(trace[name], marker, name))) {
        assert(performance.now() < deadline, '缺少完整三路请求校准/排空标记 ' + marker + ' · ' +
          channels.filter(name => !completedMarker(trace[name], marker, name)).join(', '));
        await sleep(35);
      }
    }
    const staticCalibration = await calibrate(staticPath);
    const mediaCalibration = await calibrate(calibrationPath, 'before');
    row.calibration = { staticCalibration, mediaCalibration, pageRules: ruleIds, workerRules: worker.ruleIds, scriptURL };
    assert.equal(staticCalibration.status, 200);
    assert.equal(staticCalibration.bytes, calibrationBytes);
    assert(trace.page.some(request => request.path === staticPath && ruleIds.includes(request.ruleId)), '页面校准未应用限速规则');
    assert.equal(mediaCalibration.status, 206);
    assert.equal(mediaCalibration.bytes, calibrationBytes);
    assert(mediaCalibration.ms >= 400);
    await waitForMarker('before');
    assert(trace.worker.some(request => request.marker === 'before' && worker.ruleIds.includes(request.ruleId)),
      '鉴权校准未应用 Worker 限速规则');

    row.status = 'FIXTURE_FAILED';
    // 使用已导入的固定合成工程和正常编辑入口。
    await project.evaluate(node => node.click());
    await page.getByTestId('tab-cut').press('Enter');
    const getFrame = async (wanted, after = 0) => {
      const handle = await page.waitForFunction(({ wanted, after }) => {
        const frame = window.s4DragLatch.frame();
        return frame?.paused && frame.at >= after && Object.entries(wanted).every(([key, value]) => frame[key] === value) && frame;
      }, { wanted, after });
      return handle.jsonValue();
    };
    row.anchor = await getFrame({ source: 1, frame: 111, pts: 4440000, path: lowPath });
    const slider = page.getByRole('slider', { name: '进度', exact: true });
    const duration = Number(await slider.getAttribute('aria-valuemax'));
    const box = await slider.boundingBox();
    assert(box && duration === 96, '合成时间线长度或进度条不符');

    row.status = 'GUARD_FAILED';
    const point = sec => ({ x: box.x + box.width * sec / duration, y: box.y + box.height / 2 });
    const start = point(Number(await slider.getAttribute('aria-valuenow')));
    const end = point(targetSec);
    const read = () => page.evaluate(() => window.s4DragLatch.read());
    const sendTouch = (type, p) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: p ? [{ ...p, id: 1 }] : [] });
    const before = await read();
    assert(before.foreground && before.link.weak, '按下前没有前台弱网信号');
    if (!touch) await page.mouse.move(start.x, start.y);
    if (touch) {
      await sendTouch('touchStart', start);
      await sendTouch('touchMove', end);
    } else {
      await page.mouse.down();
      await page.mouse.move(end.x, end.y, { steps: 3 });
    }
    row.sliderSec = Number(await slider.getAttribute('aria-valuenow'));
    assert.equal(Math.floor(row.sliderSec * 25), target.frame, '指针未到达目标帧');
    await cdp.send('Network.overrideNetworkState', fastReport);
    await page.waitForFunction(holdMs => {
      const { mono, links, pointers } = window.s4DragLatch.read();
      const fast = links.find(row => row.fast && row.mono > pointers[0]?.mono);
      return pointers.length > 2 || (fast && mono - fast.mono >= holdMs);
    }, holdMs);
    row.beforeEnd = await read();
    assert.deepEqual(row.beforeEnd.pointers.map(row => row.type), ['pointerdown', 'gotpointercapture'],
      '结束命令前已经发生终止或丢失捕获');
    assert(row.beforeEnd.captured && row.beforeEnd.ownerId === row.beforeEnd.pointers[0].id,
      '结束命令前未持续捕获同一指针');
    row.commandAt = now();
    if (touch) await sendTouch('touchCancel');
    else await page.mouse.up();
    await page.waitForFunction(() => window.s4DragLatch.read().pointers.some(row => row.type === 'lostpointercapture'));
    const gesture = verifyGesture({ beforeEnd: row.beforeEnd, commandAt: row.commandAt, input: await read(),
      pointerType: touch ? 'touch' : 'mouse', terminal: touch ? 'pointercancel' : 'pointerup' });
    assert.equal(await workerURL(), scriptURL);

    // 先取正帧，再在完整观察窗结束和三路排空后分别重新采样。
    const readFrame = () => page.evaluate(() => window.s4DragLatch.frame());
    row.releaseFrame = await getFrame(target, gesture.interval.end.at).catch(error => {
      if (error.name !== 'TimeoutError') throw error;
      return null;
    });
    if (row.releaseFrame) {
      await page.waitForFunction(deadline => performance.now() >= deadline, row.releaseFrame.sampledAt + settleMs);
    }
    row.settledFrame = await readFrame();
    row.drainCalibration = await calibrate(calibrationPath, 'after');
    assert.equal(row.drainCalibration.status, 206);
    assert.equal(row.drainCalibration.bytes, calibrationBytes);
    await waitForMarker('after');
    assert(trace.worker.some(request => request.marker === 'after' && worker.ruleIds.includes(request.ruleId)),
      '排空标记未应用 Worker 限速规则');
    assert.equal(await workerURL(), scriptURL);
    row.drainedFrame = await readFrame();
    row.composite = await captureComposite(page, cdp, join(process.env.S4_CACHE_OUT, name + '.png'), readFrame);
    await Promise.all([worker.drain(), cdp.send('Runtime.evaluate', { expression: '0' })]);
    assert.equal(await workerURL(), scriptURL);
    row.input = await read();
    row.audit = await page.evaluate(() => window.s4RangeEvidence());
  } catch (error) {
    row.error = String(error.stack ?? error);
  } finally {
    if (page) {
      row.input ??= await page.evaluate(() => window.s4DragLatch?.read()).catch(() => null);
      row.audit ??= await page.evaluate(() => window.s4RangeEvidence?.()).catch(() => null);
    }
    await beforeCutoff(context.close());
  }
}

async function beforeCutoff(operation) {
  let timer;
  try {
    return await Promise.race([operation, new Promise((_, reject) => {
      timer = setTimeout(() => reject(new Error('清理超过采集截止时间')), timeout);
    })]);
  } finally {
    clearTimeout(timer);
  }
}

const raw = { status: 'GUARD_FAILED', profile: weakNetwork, holdMs, settleMs, target, cases: [] };
let browser;
try {
  assert(process.env.S4_CACHE_TEST_PASSWORD, '需要隔离合成帐号密码 S4_CACHE_TEST_PASSWORD');
  const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
    args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  raw.browser = browser.version();
  for (const name of ['mouse-release', 'touch-cancel']) {
    const row = { name };
    // 各场景使用独立的 origin 和 Worker 见证。
    const trace = Object.fromEntries(channels.map(name => [name, []]));
    const witness = randomUUID();
    const gateway = await startLatchObserver(process.env.S4_CACHE_ORIGIN, trace.origin, witness);
    const sealed = await closeAndSeal(row, trace, async () => {
      try {
        await runCase(browser, gateway, name, row, trace, witness);
      } finally {
        await beforeCutoff(gateway.close());
      }
    }, now);
    raw.cases.push(classifySealed(sealed, target, lowPath));
  }
  raw.status = raw.cases.every(row => row.status === 'PASS') ? 'PASS' : 'CASES_FAILED';
} catch (error) {
  raw.error = String(error.stack ?? error);
} finally {
  await browser?.close();
  await writeFile(join(process.env.S4_CACHE_OUT, 'drag-latch.json'), JSON.stringify(raw, null, 2) + '\n');
  console.log(JSON.stringify({ status: raw.status, cases: raw.cases.map(({ name, status, error }) => ({ name, status, error })) }));
  if (raw.status !== 'PASS') process.exitCode = 1;
}
