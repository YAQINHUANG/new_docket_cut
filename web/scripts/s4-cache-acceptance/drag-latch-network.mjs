import assert from 'node:assert/strict';
import { request } from 'node:http';
import { loopbackServer, now } from './continuation-probe.mjs';
import { holdRoute } from './drag-latch-result.mjs';

export const calibrationPath = '/files/proxy/4_480.mp4';
export const staticPath = '/__s4_calibration.bin';
export const markerKey = '__s4_drag_latch';
export const witnessHeader = 'x-s4-observer-worker';
const range = headers => Object.entries(headers).find(([key]) => key.toLowerCase() === 'range')?.[1];
const content = (headers, name) => Object.entries(headers).find(([key]) => key.toLowerCase() === name)?.[1];
const watched = path => holdRoute(path) || path === staticPath;
const requestKey = (url, method, requestedRange) => JSON.stringify([url.pathname + url.search, method, requestedRange]);

export function observeRequests(receive, origin, rows) {
  const requests = new Map();
  const rules = new Map();
  receive('Network.requestWillBeSent', event => {
    const url = new URL(event.request.url);
    if (url.origin !== origin || !watched(url.pathname)) return;
    const requestedRange = range(event.request.headers);
    const row = { id: event.requestId, path: url.pathname, marker: url.searchParams.get(markerKey),
      at: event.wallTime * 1000, tick: event.timestamp, delivered: now(), range: requestedRange,
      key: requestKey(url, event.request.method, requestedRange),
      chunks: [], ruleId: rules.get(event.requestId) };
    requests.set(row.id, row);
    rows.push(row);
  });
  receive('Network.requestWillBeSentExtraInfo', ({ requestId, appliedNetworkConditionsId }) => {
    rules.set(requestId, appliedNetworkConditionsId);
    const row = requests.get(requestId);
    if (row) row.ruleId = appliedNetworkConditionsId;
  });
  receive('Network.responseReceived', ({ requestId, response }) => {
    const row = requests.get(requestId);
    if (row) Object.assign(row, { status: response.status, contentRange: content(response.headers, 'content-range'),
      contentLength: Number(content(response.headers, 'content-length')), fromWorker: response.fromServiceWorker });
  });
  receive('Network.dataReceived', ({ requestId, timestamp, dataLength }) => {
    const row = requests.get(requestId);
    if (row) row.chunks.push([row.at + (timestamp - row.tick) * 1000, dataLength]);
  });
  for (const type of ['loadingFinished', 'loadingFailed']) receive('Network.' + type, ({ requestId, timestamp, encodedDataLength }) => {
    const row = requests.get(requestId);
    if (row) {
      row[type === 'loadingFinished' ? 'finished' : 'failed'] = row.at + (timestamp - row.tick) * 1000;
      row.encodedDataLength = encodedDataLength;
    }
  });
}

export async function startLatchObserver(upstream, rows, witness) {
  const base = new URL(upstream);
  assert(base.hostname === '127.0.0.1' && base.protocol === 'http:', '需要隔离的 loopback 服务');
  return loopbackServer((incoming, outgoing) => {
    const arrival = now();
    const url = new URL(incoming.url, base);
    const { [witnessHeader]: source, ...headers } = incoming.headers;
    const requestedRange = range(headers);
    const row = watched(url.pathname) ? { id: rows.length + 1, path: url.pathname,
      marker: url.searchParams.get(markerKey), at: arrival, range: requestedRange,
      key: requestKey(url, incoming.method, requestedRange), viaWorker: source === witness, chunks: [] } : null;
    if (row) {
      rows.push(row);
      outgoing.on('finish', () => { row.finished = now(); });
      outgoing.on('close', () => { if (!row.finished) row.failed = now(); });
    }
    const forwarding = request(url, { method: incoming.method, headers }, response => {
      if (row) {
        row.status = response.statusCode;
        row.contentRange = content(response.headers, 'content-range');
        row.contentLength = Number(content(response.headers, 'content-length'));
        response.on('data', chunk => row.chunks.push([now(), chunk.length]));
      }
      outgoing.writeHead(response.statusCode, response.headers);
      response.on('error', () => outgoing.destroy());
      response.pipe(outgoing);
    });
    forwarding.on('error', () => { if (!outgoing.headersSent) outgoing.writeHead(502); outgoing.end(); });
    outgoing.on('close', () => { if (!outgoing.writableFinished) forwarding.destroy(); });
    incoming.pipe(forwarding);
  });
}
