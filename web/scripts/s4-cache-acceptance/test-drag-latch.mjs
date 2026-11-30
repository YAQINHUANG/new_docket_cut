import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { test } from 'node:test';
import { calibrationPath, observeRequests } from './drag-latch-network.mjs';
import { createHoldRecorder } from './drag-latch-pointer.mjs';
import { verifyComposite } from './drag-latch-composite.mjs';
import { calibrationBytes, channels, classifySealed, closeAndSeal, heldTraffic, holdMs, settleMs, verifyDrain, verifyGesture,
  verifyNoHeldRequests, verifySettledFrames } from './drag-latch-result.mjs';

const base = 1_000_000;
const interval = { down: base + 100, up: base + 350 };
const target = { source: 1, frame: 477, pts: 19080000, path: '/files/proxy/1.mp4' };
const lowPath = '/files/proxy/1_480.mp4';
const active = { element: 1, generation: 1, current: 'http://example.test' + lowPath };
const weak = { weak: true, fast: false };
const fast = { weak: false, fast: true };

function gesture(endAt = 335) {
  const pointer = { id: 3, input: 'touch', visibility: 'visible', onSlider: true, trusted: true };
  const at = (type, mono, link, captured) => ({ ...pointer, type, mono, at: base + mono, link, captured });
  const down = { ...at('pointerdown', 100, weak, false), active };
  const capture = at('gotpointercapture', 105, weak, true);
  const end = { ...at('pointercancel', endAt, fast, true), active };
  const lost = at('lostpointercapture', endAt + 1, fast, false);
  return {
    beforeEnd: { pointers: [down, capture], ownerId: 3, foreground: true, captured: true,
      mono: 325, at: base + 325, link: fast },
    commandAt: base + 326,
    input: { interval: { ownerId: 3, start: down, end }, pointers: [down, capture, end, lost], foreground: true, link: fast,
      links: [{ ...fast, mono: 120, at: base + 120 }] },
    pointerType: 'touch', terminal: 'pointercancel',
  };
}

test('真实结束前连续快网至少 200 ms 且持有同一指针', () => {
  assert.equal(verifyGesture(gesture()).fastHoldMs, 215);
});
test('快网后 10 ms 便取消，等待驱动 200 ms 不能弥补', () => {
  assert.throws(() => verifyGesture(gesture(130)), /实际终止前的快网按住时间不足/);
});
test('发命令时已失去捕获，即使最终事件时刻满足要求也拒绝', () => {
  const evidence = gesture();
  evidence.beforeEnd.captured = false;
  assert.throws(() => verifyGesture(evidence), /未持续捕获同一指针/);
});
test('满足持续时长但真实结束先于命令，拒绝计为驱动的结束', () => {
  const evidence = gesture();
  evidence.commandAt = base + 336;
  assert.throws(() => verifyGesture(evidence), /实际终止事件早于结束命令/);
});

const fixtureMarker = (marker, at) => ({ marker, at, path: calibrationPath, status: 206,
  finished: at + 10, viaWorker: true, contentRange: 'bytes 0-65535/2712204', contentLength: calibrationBytes,
  chunks: [[at + 9, calibrationBytes]] });
const traceWithMarkers = () => Object.fromEntries(channels.map(name => [
  name, [fixtureMarker('before', base + 40), fixtureMarker('after', base + 600)],
]));
const fakeStart = (cdp, path) => cdp.emit('Network.requestWillBeSent', {
  requestId: 'late', wallTime: (base + 150) / 1000, timestamp: 42,
  request: { url: 'http://127.0.0.1:9' + path, headers: { Range: 'bytes=0-' } },
});

for (const [name, path] of [
  ['波形', '/api/projects/1/sources/2/waveform'],
  ['普通缩略条', '/api/projects/1/sources/2/strip/4'],
  ['精细缩略条', '/api/projects/1/sources/2/frame-strip/4'],
]) test('新' + name + '请求属于按住期间流量', () => {
  const trace = traceWithMarkers();
  const cdp = new EventEmitter();
  observeRequests(cdp.on.bind(cdp), 'http://127.0.0.1:9', trace.page);
  fakeStart(cdp, path);
  assert.equal(trace.page.at(-1).path, path);
  assert.throws(() => verifyNoHeldRequests(heldTraffic(trace, interval)), /page 按住期间发起了新/);
});

for (const name of ['page', 'worker']) test(name + ' 迟送 CDP 起始事件按真实起始时刻分类', () => {
  const trace = traceWithMarkers();
  const cdp = new EventEmitter();
  observeRequests(cdp.on.bind(cdp), 'http://127.0.0.1:9', trace[name]);
  // 已完成手势后才送来早于松手的 requestWillBeSent。
  fakeStart(cdp, target.path);
  assert(trace[name].at(-1).delivered > interval.up);
  verifyDrain(trace, interval);
  assert.throws(() => verifyNoHeldRequests(heldTraffic(trace, interval)), new RegExp(name + ' 按住期间'));
});

for (const name of channels) test(name + ' 缺少完整排空标记时不能以零新请求通过', () => {
  const trace = traceWithMarkers();
  trace[name].pop();
  assert.throws(() => verifyDrain(trace, interval), new RegExp(name + ' 缺少手势后的完整排空标记'));
});
test('空源站观察器缺少前置校准，不能按空数组通过', () => {
  const trace = traceWithMarkers();
  trace.origin = [];
  assert.throws(() => verifyDrain(trace, interval), /origin 缺少按下前的完整校准/);
});
test('Worker 只提供请求和响应完成时，在途字节未知', () => {
  const trace = traceWithMarkers();
  for (const row of trace.worker) row.chunks = [];
  verifyDrain(trace, interval);
  const traffic = heldTraffic(trace, interval);
  assert.equal(traffic.worker.inFlight, null);
  assert.deepEqual(traffic.page.inFlight, []);
  verifyNoHeldRequests(traffic);
  delete trace.worker.at(-1).finished;
  assert.throws(() => verifyDrain(trace, interval), /worker 缺少手势后的完整排空标记/);
});
test('发包时间不可用的通道必须失败', () => {
  const trace = traceWithMarkers();
  trace.worker.push({ path: target.path, chunks: [] });
  assert.throws(() => verifyDrain(trace, interval), /worker 请求起始时刻不可用/);
});
test('三路排空后区分旧请求的在途字节和松手时才发起的请求', () => {
  const trace = traceWithMarkers();
  for (const rows of Object.values(trace)) {
    rows.push({ path: target.path, id: 'prior', at: base + 90, chunks: [[base + 110, 512], [base + 351, 500]] });
    rows.push({ path: target.path, id: 'released', at: interval.up, chunks: [[base + 375, 400]] });
  }
  verifyDrain(trace, interval);
  const result = heldTraffic(trace, interval);
  verifyNoHeldRequests(result);
  for (const name of channels) assert.equal(result[name].inFlight[0].bytes, 512);
});
function lateOrigin() {
  const trace = traceWithMarkers();
  const request = { key: '同一请求的 URL、方法和 Range', path: '/api/projects/1/sources/1/strip/strip_000.jpg',
    id: 'strip', finished: base + 170, status: 200, contentLength: 512, chunks: [[base + 160, 512]] };
  trace.page.push({ ...request, at: base + 80, fromWorker: true });
  trace.worker.push({ ...request, at: base + 90 });
  trace.origin.push({ ...request, at: base + 150, viaWorker: true });
  return trace;
}
test('三路唯一匹配时，将松手前才抵达源站的旧请求保留为在途', () => {
  const traffic = heldTraffic(lateOrigin(), interval);
  verifyNoHeldRequests(traffic);
  assert.equal(traffic.origin.arrivalsFromEarlier.length, 1);
  assert.equal(traffic.origin.inFlight[0].bytes, 512);
});
test('重复身份导致源站归属含糊时，拒绝把新到达当成旧请求', () => {
  const trace = lateOrigin();
  trace.page.push({ ...trace.page.at(-1), at: interval.up + 10 });
  const traffic = heldTraffic(trace, interval);
  assert.equal(traffic.origin.unresolved.length, 1);
  assert.deepEqual(traffic.origin.started, []);
});
test('尚未完成的按下前请求，也可凭 Worker 见证和唯一三路对应归类', () => {
  const trace = lateOrigin();
  for (const rows of Object.values(trace)) {
    delete rows.at(-1).finished;
    delete rows.at(-1).status;
    delete rows.at(-1).contentLength;
  }
  delete trace.page.at(-1).fromWorker;
  const traffic = heldTraffic(trace, interval);
  assert.equal(traffic.origin.arrivalsFromEarlier.length, 1);
  assert.deepEqual(traffic.origin.unresolved, []);
  assert.deepEqual(traffic.origin.started, []);
});

const frames = () => {
  const sample = { ...target, paused: true, visible: true, sampledAt: holdMs };
  return { initial: sample, settled: { ...sample, sampledAt: holdMs + settleMs },
    drained: { ...sample, sampledAt: holdMs + settleMs + 500 } };
};
test('正帧在完整观察窗结束和三路排空后仍正确', () => {
  verifySettledFrames(frames(), target);
});
test('正帧在 +400 ms 被错误帧替换，排空后恢复也必须失败', () => {
  const observed = frames();
  observed.settled.frame = 478;
  observed.settled.pts = 19120000;
  assert.throws(() => verifySettledFrames(observed, target), /settled 画面未保持/);
});
test('排空时同一帧已被换成低清路径，必须失败', () => {
  const observed = frames();
  observed.drained.path = '/files/proxy/1_480.mp4';
  assert.throws(() => verifySettledFrames(observed, target), /drained 画面未保持/);
});
test('提前一次采样不能替代完整观察窗', () => {
  const observed = frames();
  observed.settled.sampledAt--;
  assert.throws(() => verifySettledFrames(observed, target), /早于完整观察窗口/);
});

test('第二指针的按下和终止不能变更主指针的快照或区间', () => {
  const recorder = createHoldRecorder();
  const event = (type, id, at) => ({ type, id, at, trusted: true });
  let reads = 0;
  const snapshot = () => ({ element: ++reads, generation: 1 });
  recorder.record(event('pointerdown', 3, 10), true, snapshot);
  recorder.record(event('pointerdown', 4, 15), true, snapshot);
  recorder.record(event('pointercancel', 4, 20), true, snapshot);
  assert.equal(recorder.read().interval, undefined);
  recorder.record(event('pointerup', 3, 40), true, snapshot);
  const interval = recorder.read().interval;
  recorder.record(event('pointerup', 4, 50), true, snapshot);
  assert.equal(recorder.read().interval, interval);
  assert(Object.isFrozen(interval) && Object.isFrozen(interval.start.active));
  assert.deepEqual([interval.ownerId, interval.start.at, interval.end.at, reads], [3, 10, 40, 2]);
});
test('未获真实指针归属时不生成开始或结束边界', () => {
  const recorder = createHoldRecorder();
  const snapshot = () => assert.fail('不可采集无归属快照');
  recorder.record({ type: 'pointerdown', id: 3, trusted: false }, true, snapshot);
  recorder.record({ type: 'pointerup', id: 3, trusted: true }, true, snapshot);
  assert.deepEqual(recorder.read().pointers, []);
});

function sealedFixture() {
  const { initial, settled, drained } = frames();
  const view = {
    before: { ...drained, mono: 1, active, view: {} }, after: { ...drained, mono: 1, active, view: {} },
    node: 21, afterNode: 21, hits: Array(13).fill(21),
    levels: Array.from({ length: 13 }, (_, bit) => ((target.source << 10) | target.frame) & (1 << bit) ? 255 : 0),
  };
  return { ...gesture(), name: 'touch-cancel', releaseFrame: initial, settledFrame: settled, drainedFrame: drained,
    composite: view, audit: { events: [{ type: 'active', at: base + 340, owner: { assigned: 'http://example.test' + target.path } }] } };
}
const cutoff = () => base + 800;

test('清理时迟到的发起事件进入实际封存结果，并导致失败', async () => {
  const trace = traceWithMarkers();
  const snapshot = await closeAndSeal(sealedFixture(), trace, async () => {
    await Promise.resolve();
    trace.page.push({ path: target.path, at: interval.down + 15, chunks: [] });
  }, cutoff);
  assert.equal(classifySealed(snapshot, target, lowPath).status, 'REGRESSION_FAILED');
  assert.equal(snapshot.trace.page.length, 3);
  trace.page.length = 0;
  assert.equal(snapshot.trace.page.length, 3);
});
test('完整封存正例通过，源站未能归属的到达是 INCONCLUSIVE', async () => {
  const trace = traceWithMarkers();
  const snapshot = await closeAndSeal(sealedFixture(), trace, async () => {}, cutoff);
  assert.equal(classifySealed(snapshot, target, lowPath).status, 'PASS');
  trace.origin.push({ path: target.path, at: interval.down + 15, chunks: [] });
  const unknown = await closeAndSeal(sealedFixture(), trace, async () => {}, cutoff);
  const result = classifySealed(unknown, target, lowPath);
  assert.equal(result.status, 'INCONCLUSIVE');
  assert.equal(result.held.traffic.origin.unresolved.length, 1);
  assert.equal(result.held.traffic.origin.started.length, 0);
});
test('清理未闭合时不能从未排空的轨迹通过', async () => {
  const trace = traceWithMarkers();
  const snapshot = await closeAndSeal(sealedFixture(), trace, async () => { throw Error('cutoff'); }, cutoff);
  assert.equal(classifySealed(snapshot, target, lowPath).status, 'GUARD_FAILED');
});
test('原生帧正确但合成视口完全遮挡，判为失败', () => {
  const { composite } = sealedFixture();
  verifyComposite(composite, target);
  assert.throws(() => verifyComposite({ ...composite, hits: Array(13).fill(42) }, target), /遮挡/);
  assert.throws(() => verifyComposite({ ...composite, levels: Array(13).fill(0) }, target), /合成截图/);
});
