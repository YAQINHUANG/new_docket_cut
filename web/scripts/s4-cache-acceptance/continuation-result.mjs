import { readFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';

const boundaryMs = 8;
const pathname = url => url ? new URL(url).pathname : null;
const usesPath = (video, path) => video && [video.assigned, video.current, ...(video.sources ?? [])]
  .some(url => pathname(url) === path);
const playerList = row => row.player ? [row.player] : row.players ?? [];

function playedSources(trace, before) {
  const matching = new Map();
  for (const entry of trace.players.filter(entry => entry.event === 'playerEventsAdded')) {
    for (const { value, timestamp } of entry.events) {
      const { event, url } = JSON.parse(value);
      if (event !== 'kLoad') continue;
      const request = trace.requests[0];
      if (!request) continue;
      const at = request.at + (timestamp - request.tick) * 1000;
      if (at <= before) matching.set(entry.playerId, [...(matching.get(entry.playerId) ?? []), { url, at }]);
    }
  }
  return matching;
}

function matchedServer(trace, request) {
  const candidates = trace.server.filter(row => row.path === request.path && row.range === request.range &&
    row.method === 'GET' && row.status === 206 && request.status === 206 &&
    row.contentRange === request.contentRange && row.at >= request.at - boundaryMs && row.at - request.at < 2000);
  return candidates.length === 1 ? candidates[0] : null;
}

function identityCheck(trace, gesture, control, held) {
  const { down, up } = gesture;
  const old = down.active;
  const release = up.active;
  const loads = playedSources(trace, up.at);
  const loadsForSource = [...loads].flatMap(([playerId, entries]) => entries.filter(entry => pathname(entry.url) === trace.path)
    .map(entry => ({ playerId, ...entry })));
  const [load] = loadsForSource;
  const player = trace.players.flatMap(playerList).find(player => player.playerId === load?.playerId);
  const altElements = [...(down.inventory ?? []), ...(up.inventory ?? []), ...held.map(row => row.owner)]
    .filter(owner => usesPath(owner, trace.path) && owner.element !== old?.element);
  const startNode = trace.backend.before;
  const sameNode = Boolean(startNode && trace.backend.after === startNode);
  const sameGeneration = Boolean(old && release && old.attached && release.attached &&
    old.element === release.element && old.generation === release.generation &&
    pathname(old.current) === trace.path && old.current === release.current && old.assigned === release.assigned &&
    !old.srcObject && !release.srcObject);
  const replacements = held.filter(row => ['active', 'loadstart', 'emptied'].includes(row.type) ||
    (['insert', 'remove'].includes(row.type) && row.owner?.element === old?.element));
  const writes = held.filter(row => row.kind === 'app' && !['insert', 'remove', 'active'].includes(row.type));
  const isolatedControl = control && down.inventory?.length === 1 && up.inventory?.length === 1 && loads.size === 1;
  const binding = startNode && player?.domNodeId === startNode ? 'DIRECT_BACKEND_NODE'
    : isolatedControl ? 'SOLE_CONTROL_ELEMENT' : 'UNAVAILABLE';
  const clean = sameNode && sameGeneration && altElements.length === 0 && replacements.length === 0 && writes.length === 0 &&
    loadsForSource.length === 1 && load.at < down.at - boundaryMs;
  return { clean, binding, sameNode, startNode, releaseNode: trace.backend.after, sameGeneration,
    old, release, alternateElements: [...new Set(altElements.map(owner => owner.element))],
    load, reportedDomNode: player?.domNodeId ?? null, heldAppWrites: writes, heldReplacements: replacements };
}

export function continuationResult(raw) {
  const control = raw.mode === 'control';
  const trace = control ? raw : raw.native;
  const gesture = trace?.dom?.gestures[0];
  if (!gesture?.down || !gesture?.up) return { result: 'NOT_PROVEN', reason: 'NO_COMPLETE_GESTURE', errors: raw.errors };
  const start = gesture.down.at;
  const stop = gesture.up.at;
  const held = trace.dom.events.filter(row => row.at >= start && row.at < stop);
  const identity = identityCheck(trace, gesture, control, held);
  const foreground = gesture.down.visibility === 'visible' && gesture.up.visibility === 'visible' && gesture.up.type === 'pointerup';
  const quiet = trace.requests.filter(row => row.at < start - boundaryMs);
  const during = trace.requests.filter(row => row.at > start + boundaryMs && row.at < stop - boundaryMs);
  const ambiguousPhase = trace.requests.filter(row => Math.min(Math.abs(row.at - start), Math.abs(row.at - stop)) <= boundaryMs);
  const after = trace.requests.filter(row => row.at > stop + boundaryMs);
  const serverEvent = row => ({ ...row, offsetMs: row.at - stop,
    pageRequest: trace.requests.find(request => matchedServer(trace, request)?.id === row.id)?.id });
  const serverDuring = trace.server.filter(row => row.at > start + boundaryMs && row.at < stop - boundaryMs)
    .map(serverEvent);
  const inFlight = quiet.map(row => ({ id: row.id, path: row.path, range: row.range,
    bytes: row.chunks.filter(([at]) => at >= start && at < stop).reduce((sum, [, bytes]) => sum + bytes, 0) }))
    .filter(row => row.bytes !== 0);
  const newRequests = during.map(row => {
    const predecessor = quiet.findLast(prior => row.path === prior.path && prior.type === 'Media');
    const beforeServer = predecessor && matchedServer(trace, predecessor);
    const server = matchedServer(trace, row);
    const secondNative = row.path === trace.path && row.type === 'Media' && row.initiator !== 'script' &&
      predecessor?.id !== row.id && predecessor?.frame === row.frame && predecessor?.loader === row.loader &&
      predecessor?.outcome === 'loadingFinished' && predecessor.ended <= row.at && beforeServer?.finished <= row.at &&
      identity.load?.at <= predecessor.at && beforeServer?.id !== server?.id && server?.at < stop - boundaryMs;
    const eligible = secondNative && identity.clean && identity.binding !== 'UNAVAILABLE' && foreground &&
      ambiguousPhase.length === 0 && during.length === 1 && (control || row.worker === true);
    return { id: row.id, path: row.path, range: row.range, offsetMs: row.at - start, server,
      predecessor: predecessor?.id, beforeServer, eligible };
  });
  const row = raw.rows?.find(row => row.kind === 'native-continuation');
  const correct = row?.observation?.correct;
  const finalFrame = correct && { source: correct.pixels.ident, frame: correct.pixels.frame, pts: correct.pts,
    timeMs: correct.visibleAt - row.observation.start };
  const reasons = [];
  if (!foreground) reasons.push('FOREGROUND_OR_POINTER_CANCEL');
  if (!identity.clean || identity.binding === 'UNAVAILABLE') reasons.push('IDENTITY_NOT_PROVEN');
  if (!newRequests.length) reasons.push('NO_NEW_MEDIA_REQUEST_DURING_HOLD');
  if (ambiguousPhase.length) reasons.push('REQUEST_AT_INPUT_BOUNDARY');
  if (serverDuring.some(row => !row.pageRequest)) reasons.push('HTTP_REQUEST_WITHOUT_PAGE_LINK');
  if (newRequests.length && !newRequests.some(row => row.eligible)) reasons.push('ATTRIBUTION_NOT_PROVEN');
  if (!control && (!raw.workerStartup || trace.workerAfter !== raw.workerStartup || !finalFrame)) reasons.push('PRODUCT_VALIDATION_INCOMPLETE');
  if (raw.errors.length) reasons.push('RUN_ERROR');
  return { result: reasons.length ? 'NOT_PROVEN' : control ? 'CONTROL_POSITIVE' : 'PRODUCT_POSITIVE',
    reasons, path: trace.path, holdMs: stop - start, identity, inFlight, newRequests, serverDuring,
    ambiguousPhase: ambiguousPhase.map(row => row.id),
    serverAfter: trace.server.filter(row => row.at > stop + boundaryMs).map(serverEvent),
    after: after.map(row => ({ id: row.id, path: row.path, range: row.range, offsetMs: row.at - stop,
      status: row.status, worker: row.worker, serverId: matchedServer(trace, row)?.id })),
    finalFrame, errors: raw.errors };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const raw = JSON.parse(await readFile(process.argv[2], 'utf8'));
  console.log(JSON.stringify(continuationResult(raw), null, 2));
}
