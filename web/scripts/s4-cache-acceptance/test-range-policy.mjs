import assert from 'node:assert/strict';
import { test } from 'node:test';
import { dragSummary } from './range-policy.mjs';

const oldPath = '/files/proxy/1_480.mp4';
const targetPath = '/files/proxy/2_480.mp4';
const owner = (pathname, element, generation = 1) => ({ element, generation, attached: true,
  current: 'http://127.0.0.1' + pathname, assigned: 'http://127.0.0.1' + pathname });
const old = owner(oldPath, 1);
const next = owner(targetPath, 2);
const request = (id, pathname, start, extra = {}) => ({ id, pathname, start, range: 'bytes=0-',
  resourceType: 'Media', initiator: 'other', data: [], ...extra });
const event = (at, type, owner, kind = 'app') => ({ at, type, owner, kind, costMs: 0 });
function summarize(requests, events = []) {
  const down = { at: 100, type: 'pointerdown', x: 5, active: old, visibility: 'visible', costMs: 0 };
  const up = { at: 480, type: 'pointerup', x: 12, active: old, visibility: 'visible', costMs: 0 };
  return dragSummary({ rangePlan: [{ name: 'cross' }], quietAfterReleaseMs: 400, requests, timelineRequests: [],
    rows: [{ kind: 'range-anchor', gesture: 'cross', pathname: oldPath, observation: { correct: true } },
      { kind: 'range-gesture', gesture: 'cross', ident: 2, frame: 25, pathname: targetPath,
        observation: { correct: { visibleAt: 840 }, start: 480, atRead: 875 } }],
    rangeTrace: { events, gestures: [{ name: 'cross', down, up, points: [down, up], mutations: [] }] },
  }, { 2: [{ pts_time: '1.0000', pos: '100', size: '100' }] })[0];
}

test('separates in-flight bytes, held target, ambiguous input phase and final packet', () => {
  const result = summarize([
    request('in-flight', oldPath, 20, { data: [[100, 512]] }),
    request('early', targetPath, 300),
    request('boundary', targetPath, 475),
    request('final', targetPath, 720, { contentRange: 'bytes 80-800/1000', data: [[110, 140]] }),
  ]);
  assert.deepEqual(result.inFlight.map(row => [row.id, row.bytes]), [['in-flight', 512]]);
  assert.deepEqual(result.newDuring.map(row => [row.id, row.result]), [
    ['early', 'EARLY TARGET'], ['boundary', 'UNKNOWN INPUT PHASE'],
  ]);
  assert.deepEqual(result.afterRelease.map(row => [row.id, row.broughtFinalPacket]), [['final', true]]);
});

test('source insertion, activation and a unique native load identify an early app source change', () => {
  const held = [request('new-player', targetPath, 150)];
  const change = [event(147, 'insert', next), event(147, 'active', next), event(154, 'loadstart', next, 'native')];
  assert.equal(summarize(held, change).newDuring[0].result, 'APP SOURCE CHANGE');
  assert.equal(summarize(held, [...change, event(153, 'loadstart', owner(targetPath, 3), 'native')])
    .newDuring[0].result, 'EARLY TARGET');
});

test('sequential bytes and same URL do not establish element or generation ownership', () => {
  const held = [request('previous', oldPath, 10, { data: [[120, 650]] }),
    request('possibly-native', oldPath, 150, { range: 'bytes=650-' })];
  for (const competing of [[], [event(135, 'currentTime', old)],
    [event(136, 'load', owner(oldPath, 1, 2))], [event(136, 'insert', owner(oldPath, 4))]]) {
    const [classified] = summarize(held, competing).newDuring;
    assert.equal(classified.offsetDelta, 0);
    assert.equal(classified.result, 'UNKNOWN OWNER');
  }
  assert.equal(summarize([request('script', oldPath, 200, { initiator: 'script' })]).newDuring[0].result, 'APP REQUEST');
});
