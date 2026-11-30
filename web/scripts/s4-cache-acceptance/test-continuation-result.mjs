import assert from 'node:assert/strict';
import { test } from 'node:test';
import { continuationResult } from './continuation-result.mjs';

const path = '/source.mp4';
const url = 'http://127.0.0.1' + path;
const old = { element: 1, generation: 1, assigned: url, current: url, attached: true };
function isolated() {
  const down = { at: 200, type: 'pointerdown', visibility: 'visible', active: old, inventory: [old] };
  const up = { ...down, at: 800, type: 'pointerup' };
  const first = { id: 'before', at: 100, range: 'bytes=0-', contentRange: 'bytes 0-99/200', path,
    tick: 8, type: 'Media', frame: 'frame', loader: 'loader', status: 206,
    ended: 350, outcome: 'loadingFinished', chunks: [[210, 50]] };
  const next = { ...first, id: 'during', at: 420, range: 'bytes=100-', contentRange: 'bytes 100-199/200', chunks: [] };
  const server = (id, row) => ({ id, at: row.at + 2, path, range: row.range, status: 206,
    contentRange: row.contentRange, method: 'GET', finished: row.at + 10 });
  return { mode: 'control', path, backend: { before: 3, after: 3 }, errors: [],
    players: [{ event: 'playerCreated', player: { playerId: 'P' } },
      { event: 'playerEventsAdded', playerId: 'P', events: [{ timestamp: 7.998,
        value: JSON.stringify({ event: 'kLoad', url }) }] }],
    requests: [first, next], server: [server(1, first), server(2, next)],
    dom: { gestures: [{ down, up }], events: [] } };
}

test('a normally completed response and a separate matching HTTP request establish the sealed control', () => {
  const sample = isolated();
  const result = continuationResult(sample);
  assert.equal(result.result, 'CONTROL_POSITIVE');
  assert.deepEqual(result.inFlight.map(row => [row.id, row.bytes]), [['before', 50]]);
  assert.equal(result.newRequests[0].server.id, 2);
  sample.requests.pop();
  sample.server.pop();
  assert.equal(continuationResult(sample).result, 'NOT_PROVEN');
  assert.deepEqual(continuationResult(sample).reasons, ['NO_NEW_MEDIA_REQUEST_DURING_HOLD']);
});

test('seek, detach, same-URL alternate player and unpaired server records cannot qualify', () => {
  for (const event of [
    { kind: 'app', type: 'currentTime', owner: old },
    { kind: 'app', type: 'remove', owner: old },
    { kind: 'app', type: 'insert', owner: { ...old, element: 9 } },
  ]) {
    const sample = isolated();
    sample.dom.events.push({ ...event, at: 220 });
    assert.equal(continuationResult(sample).result, 'NOT_PROVEN');
  }
  const sample = isolated();
  sample.server.pop();
  assert.equal(continuationResult(sample).result, 'NOT_PROVEN');
});

test('product cannot use the sealed-control fallback for missing backend DOM ownership', () => {
  const native = isolated();
  native.requests[1].worker = true;
  native.workerAfter = 'default';
  const product = { mode: 'm03', native, workerStartup: 'default', errors: [],
    rows: [{ kind: 'native-continuation', observation: { start: 800,
      correct: { pixels: { ident: 1, frame: 477 }, pts: 19080000, visibleAt: 904 } } }] };
  assert.equal(continuationResult(product).result, 'NOT_PROVEN');
  assert(continuationResult(product).reasons.includes('IDENTITY_NOT_PROVEN'));
  native.players[0].player.domNodeId = 3;
  assert.equal(continuationResult(product).result, 'PRODUCT_POSITIVE');
});
