import assert from 'node:assert/strict';
import { verifyComposite } from './drag-latch-composite.mjs';

export const holdMs = 200;
export const settleMs = 400;
export const calibrationBytes = 65536;
export const channels = ['page', 'worker', 'origin'];

export function holdRoute(path) {
  return path.startsWith('/files/proxy/') ||
    /^\/api\/projects\/\d+\/sources\/\d+\/(?:waveform|strip\/.+|frame-strip\/.+)$/.test(path);
}

export function verifyGesture({ beforeEnd, commandAt, input, pointerType, terminal }) {
  const [down, capture, end, lost] = input.pointers;
  assert.deepEqual(input.pointers.map(row => row.type), ['pointerdown', 'gotpointercapture', terminal, 'lostpointercapture']);
  assert.deepEqual(input.interval, { ownerId: down.id, start: down, end }, '缺少唯一指针归属的结束区间');
  assert(input.pointers.every(row => row.trusted && row.id === down.id && row.onSlider && row.input === pointerType &&
    row.visibility === 'visible'), '手势来源、指针归属或可见性不符');
  assert(down.link.weak && end.link.fast && input.foreground && input.link.fast, '手势前后网络或前台状态不符');
  assert.deepEqual(beforeEnd.pointers, [down, capture], '结束命令前已经发生终止或丢失捕获');
  assert(beforeEnd.foreground && beforeEnd.captured && beforeEnd.ownerId === down.id && capture.captured && end.captured &&
    beforeEnd.link.fast, '结束命令前未持续捕获同一指针');
  const reports = input.links.filter(row => down.mono < row.mono && row.mono <= end.mono);
  assert(reports.length && reports.every(row => row.fast), '按住期间缺失连续快网报告');
  const fast = reports[0];
  assert(beforeEnd.mono - fast.mono >= holdMs && end.mono - fast.mono >= holdMs,
    '实际终止前的快网按住时间不足 200 ms');
  assert(capture.mono <= beforeEnd.mono && beforeEnd.mono <= end.mono && end.mono <= lost.mono &&
    beforeEnd.at <= commandAt && commandAt <= end.at, '实际终止事件早于结束命令或时序不符');
  return { fast, interval: input.interval, fastHoldMs: end.mono - fast.mono };
}

const bytesIn = (row, match = () => true) =>
  row.chunks.reduce((sum, [at, bytes]) => match(at) ? sum + bytes : sum, 0);

export function completedMarker(rows, marker, name) {
  return rows?.some(row => row.marker === marker && (name !== 'origin' || row.viaWorker) &&
    row.status === 206 && Number.isFinite(row.finished) &&
    row.at <= row.finished && row.contentRange?.startsWith('bytes 0-65535/') &&
    (name === 'worker' ? row.contentLength : bytesIn(row)) === calibrationBytes);
}

export function verifyDrain(trace, { down, up }) {
  for (const name of channels) {
    const rows = trace[name];
    assert(rows?.every(row => Number.isFinite(row.at)), name + ' 请求起始时刻不可用');
    assert(completedMarker(rows?.filter(row => row.finished < down), 'before', name), name + ' 缺少按下前的完整校准');
    assert(completedMarker(rows?.filter(row => row.at >= up), 'after', name), name + ' 缺少手势后的完整排空标记');
  }
}

// 源站必须带本场景 Worker 见证。匹配使用请求身份和起始顺序，响应可以仍在途。
function originLaunch(row, trace) {
  if (!row.key || !row.viaWorker) return null;
  const matches = channels.map(name => trace[name].filter(candidate => candidate.key === row.key));
  if (!matches.every(rows => rows.length === 1)) return null;
  const [[page], [worker], [origin]] = matches;
  if (page.fromWorker === false || !(page.at <= worker.at && worker.at <= origin.at)) return null;
  if ([page, worker].some(r => (r.finished ?? r.failed ?? Infinity) < origin.at)) return null;
  if (['status', 'contentLength', 'contentRange'].some(field =>
    new Set([page, worker, origin].map(r => r[field]).filter(value => value != null && !Number.isNaN(value))).size > 1)) return null;
  return { page: { id: page.id, at: page.at }, worker: { id: worker.id, at: worker.at } };
}

export function heldTraffic(trace, { down, up }) {
  const during = at => down <= at && at < up;
  return Object.fromEntries(channels.map(name => {
    const rows = trace[name].filter(row => holdRoute(row.path));
    // Worker 可以证明请求起始和完成，但并非所有 Chromium 都给 Worker 提供响应块长度。
    const hasChunkEvidence = ['before', 'after'].every(marker => completedMarker(rows, marker));
    const arrivalsFromEarlier = new Map();
    const unresolved = [];
    const started = rows.filter(row => during(row.at)).filter(row => {
      if (name !== 'origin') return true;
      const launch = originLaunch(row, trace);
      if (!launch) unresolved.push(row);
      else if (launch.worker.at < down) arrivalsFromEarlier.set(row, launch);
      else return true;
      return false;
    });
    return [name, { started, unresolved, arrivalsFromEarlier: Array.from(arrivalsFromEarlier, ([arrival, prior]) => ({ arrival, prior })),
      inFlight: hasChunkEvidence ? rows.filter(row => row.at < down || arrivalsFromEarlier.has(row)).flatMap(row => {
        const bytes = bytesIn(row, during);
        return bytes ? [{ id: row.id, path: row.path, at: row.at, bytes }] : [];
      }) : null }];
  }));
}

export function verifyNoHeldRequests(traffic) {
  for (const name of channels) assert.deepEqual(traffic[name].started, [], name + ' 按住期间发起了新媒体或时间线请求');
}

export function verifySettledFrames({ initial, settled, drained }, target) {
  for (const [name, frame] of Object.entries({ initial, settled, drained })) {
    assert(frame?.paused && frame.visible && Object.entries(target).every(([key, value]) => frame[key] === value),
      name + ' 画面未保持暂停、可见的精确目标帧');
  }
  assert(settled.sampledAt - initial.sampledAt >= settleMs && drained.sampledAt >= settled.sampledAt,
    '最终画面采样早于完整观察窗口');
}

export async function closeAndSeal(row, trace, close, clock) {
  let closed = false;
  try {
    await close();
    closed = true;
  } catch (error) {
    Object.assign(row, { status: 'GUARD_FAILED', error: String(error.stack ?? error) });
  }
  return JSON.parse(JSON.stringify({ ...row, trace, cutoff: { closed, at: clock() } }));
}

export function classifySealed(evidence, target, lowPath) {
  if (evidence.error) return evidence;
  const result = { ...evidence, status: 'GUARD_FAILED' };
  try {
    const { name, input, beforeEnd, commandAt, trace, cutoff } = evidence;
    assert(cutoff?.closed, '采集器未在截止前清理');
    const touch = name === 'touch-cancel';
    const gesture = verifyGesture({ beforeEnd, commandAt, input, pointerType: touch ? 'touch' : 'mouse',
      terminal: touch ? 'pointercancel' : 'pointerup' });
    const { start, end } = gesture.interval;
    const window = { down: start.at, up: end.at };
    assert.equal(new URL(start.active.current).pathname, lowPath);
    verifyDrain(trace, window);
    const traffic = heldTraffic(trace, window);
    const app = evidence.audit.events.filter(event => start.at <= event.at && event.at < end.at && event.kind === 'app');
    const switches = evidence.audit.events.filter(event => event.at >= end.at && event.type === 'active');
    Object.assign(result, { gesture, held: { down: start.active, up: end.active, traffic, app }, releaseSwitches: switches,
      status: 'REGRESSION_FAILED' });
    const mediaIdentity = ({ element, generation, current, assigned, attached, sources, srcObject }) =>
      ({ element, generation, current, assigned, attached, sources, srcObject });
    assert.deepEqual(mediaIdentity(end.active), mediaIdentity(start.active), '按住期间媒体元素、代际或路径变化');
    assert.deepEqual(app, [], '按住期间出现应用媒体写入或替换');
    verifyNoHeldRequests(traffic);
    verifySettledFrames({ initial: evidence.releaseFrame, settled: evidence.settledFrame, drained: evidence.drainedFrame }, target);
    verifyComposite(evidence.composite, target);
    assert.equal(switches.length, 1, '手势结束后应恰好换源一次');
    assert.equal(new URL(switches[0].owner.assigned).pathname, target.path);
    result.status = 'INCONCLUSIVE';
    assert.equal(traffic.origin.unresolved.length, 0, '源站到达的请求归属不明');
    result.status = 'PASS';
  } catch (error) {
    result.error = String(error.stack ?? error);
  }
  return result;
}
