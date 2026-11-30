import { readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { pathToFileURL } from 'node:url';

const clockTolerance = 8;
const path = value => value ? new URL(value).pathname : null;
const source = owner => path(owner?.assigned || owner?.current);
const sameGeneration = (a, b) => Boolean(a && b && a.element === b.element && a.generation === b.generation);
const from = request => Number(/^bytes=(\d+)-/.exec(request.range)?.[1]);
const operation = event => event.kind === 'app' && ['currentTime', 'fastSeek', 'load', 'src'].includes(event.type);

function requestDetails(request, release) {
  return { id: request.id, pathname: request.pathname, range: request.range, fromReleaseMs: request.start - release,
    resourceType: request.resourceType, initiator: request.initiator, status: request.status,
    worker: request.fromServiceWorker, cancelled: request.cancelled };
}

function broughtFinalPacket(request, packet) {
  const first = /^bytes (\d+)-/i.exec(request.contentRange)?.[1];
  if (!packet || first === undefined) return false;
  const delivered = request.data.reduce((sum, [, size]) => sum + size, 0);
  return +first <= +packet.pos && +first + delivered >= +packet.pos + +packet.size;
}

function newActiveLoad(events, request, previous) {
  if (request.resourceType !== 'Media') return null;
  const activation = events.findLast(event => event.type === 'active' && source(event.owner) === request.pathname &&
    event.owner?.attached && !sameGeneration(previous, event.owner) && event.at <= request.start + clockTolerance);
  if (!activation) return null;
  const update = events.find(event => event.kind === 'app' && ['insert', 'src', 'load'].includes(event.type) &&
    event.owner?.element === activation.owner.element && source(event.owner) === request.pathname &&
    Math.abs(event.at - activation.at) <= clockTolerance);
  const matchingLoads = events.filter(event => event.type === 'loadstart' && path(event.owner?.current) === request.pathname &&
    Math.abs(event.at - request.start) <= clockTolerance);
  const [native] = matchingLoads;
  return update && matchingLoads.length === 1 && native.owner.element === activation.owner.element
    ? { activation, update, native } : null;
}

export function dragSummary(raw, packetMaps = {}) {
  const trace = raw.rangeTrace ?? { gestures: [], events: [] };
  const requests = [...raw.requests, ...raw.timelineRequests];
  return raw.rangePlan.map(plan => {
    const measured = trace.gestures.find(gesture => gesture.name === plan.name);
    const row = raw.rows.find(row => row.kind === 'range-gesture' && row.gesture === plan.name);
    const anchor = raw.rows.find(row => row.kind === 'range-anchor' && row.gesture === plan.name);
    if (!measured?.down || !measured.up) return { name: plan.name, result: 'NOT MEASURED' };
    const { down, up } = measured;
    const old = down.active;
    const oldPath = source(old);
    const events = trace.events.filter(event => event.at >= down.at && event.at <= up.at);
    const costs = [...events, ...measured.points, ...measured.mutations].map(event => event.costMs);
    const maxHookMs = Math.max(0, ...costs);
    const problems = [];
    if (!anchor?.observation?.correct || anchor.pathname !== oldPath || path(old?.current) !== oldPath) problems.push('anchor');
    if (down.visibility !== 'visible' || up.visibility !== 'visible') problems.push('foreground');
    if (up.type !== 'pointerup') problems.push('pointercancel');
    if (maxHookMs > 16) problems.push('probe cost');
    if (!row?.observation?.correct) problems.push('final frame');
    if (row?.observation?.noticeAfterPresentation) problems.push('stale notice');

    const inFlight = requests.filter(request => request.start < down.at - clockTolerance).flatMap(request => {
      const bytes = request.data.filter(([ms]) => request.start + ms >= down.at && request.start + ms <= up.at)
        .reduce((sum, [, size]) => sum + size, 0);
      return bytes ? [{ ...requestDetails(request, up.at), bytes }] : [];
    });
    const newDuring = requests.filter(request => request.start >= down.at - clockTolerance &&
      request.start <= up.at + clockTolerance).map(request => {
      const details = requestDetails(request, up.at);
      const start = request.start;
      if (Math.min(Math.abs(start - down.at), Math.abs(start - up.at)) <= clockTolerance) {
        return { ...details, result: 'UNKNOWN INPUT PHASE' };
      }
      if (request.initiator === 'script') return { ...details, result: 'APP REQUEST' };
      const before = events.filter(event => event.at <= start - clockTolerance);
      const change = newActiveLoad(events, request, old);
      if (change && request.pathname !== oldPath) {
        return { ...details, result: 'APP SOURCE CHANGE', change };
      }
      if (request.pathname !== oldPath) {
        return { ...details, result: request.pathname === row?.pathname ? 'EARLY TARGET' : 'OTHER SOURCE',
          attribution: 'UNKNOWN' };
      }
      // CDP does not bind Network.requestId to HTMLMediaElement. Record the evidence for review,
      // including exact predecessor bytes and competing operations, without passing an inferred owner.
      const previous = requests.findLast(older => older.pathname === request.pathname && older.start < start &&
        Number.isFinite(from(older)));
      const predecessorEnd = previous && from(previous) + previous.data
        .filter(([ms]) => previous.start + ms <= start).reduce((sum, [, size]) => sum + size, 0);
      return { ...details, result: 'UNKNOWN OWNER', old, predecessor: previous?.id, predecessorEnd,
        offsetDelta: Number.isFinite(predecessorEnd) && Number.isFinite(from(request)) ? from(request) - predecessorEnd : null,
        events: before.filter(event => source(event.owner) === request.pathname || event.type === 'active') };
    });
    const packet = packetMaps[row?.ident]?.find(packet => Math.abs(Number(packet.pts_time) - row.frame / 25) < 0.0005);
    const readUntil = (row?.observation?.atRead ?? up.at) + raw.quietAfterReleaseMs;
    const afterRelease = requests.filter(request => request.start > up.at + clockTolerance && request.start <= readUntil)
      .map(request => ({ ...requestDetails(request, up.at), target: request.pathname === row?.pathname,
        broughtFinalPacket: request.pathname === row?.pathname && broughtFinalPacket(request, packet) }));
    const presentation = row?.observation?.correct;
    return { name: plan.name, result: problems.length ? 'INCOMPARABLE' : newDuring.length ? 'HELD REQUEST' : 'NO HELD REQUEST',
      problems, old, release: up.active, hasDirectionChange: measured.points.slice(1).some((point, index) => {
        const first = point.x - measured.points[0].x;
        const recent = point.x - measured.points[index].x;
        return first * recent < 0;
      }), maxHookMs, durationMs: up.at - down.at, inFlight, newDuring, afterRelease,
      appOperations: events.filter(operation), activeChanges: events.filter(event => event.type === 'active'),
      finalFrameMs: presentation ? presentation.visibleAt - row.observation.start : null,
      firstUpdateWaiting: row?.observation?.waitingOnFirstUpdate, finalFramePacket: packet };
  });
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const raw = JSON.parse(await readFile(process.argv[2], 'utf8'));
  const packetMaps = Object.fromEntries(await Promise.all(raw.fixture.map(async ({ ident }) => {
    const entry = await readFile(join(dirname(process.argv[2]), `packets-${ident}.json`), 'utf8');
    return [ident, JSON.parse(entry).packets];
  })));
  console.log(JSON.stringify({ calibration: raw.calibration, mediaCalibration: raw.mediaCalibration,
    workerThrottle: raw.workerThrottle, worker: raw.workerStartup, errors: raw.errors, gestures: dragSummary(raw, packetMaps) }, null, 2));
}
