import { createServer, request } from 'node:http';

const host = '127.0.0.1';
export const weakNetwork = { offline: false, latency: 260, downloadThroughput: 300 * 1024,
  uploadThroughput: 160 * 1024, connectionType: 'cellular3g' };
export const holdMs = 6500;
export const now = () => performance.timeOrigin + performance.now();

export async function loopbackServer(handler) {
  const server = createServer(handler);
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, host, resolve);
  });
  return { origin: 'http://' + host + ':' + server.address().port,
    close: () => new Promise(resolve => {
      server.close(resolve);
      server.closeAllConnections();
    }) };
}

export function recordHttp(rows, incoming, outgoing) {
  const row = { id: rows.length + 1, at: now(), path: new URL(incoming.url, 'http://' + host).pathname,
    method: incoming.method, range: incoming.headers.range, destination: incoming.headers['sec-fetch-dest'] };
  rows.push(row);
  outgoing.on('finish', () => { row.finished = now(); });
  outgoing.on('close', () => { if (!row.finished) row.closed = now(); });
  return (status, headers) => Object.assign(row, { headersAt: now(), status,
    contentRange: headers['content-range'], length: headers['content-length'] });
}

export async function startProductObserver(upstream, rows) {
  assertLoopback(upstream);
  return loopbackServer((client, downstream) => {
    const observe = /^\/files\/proxy\//.test(client.url) ? recordHttp(rows, client, downstream) : null;
    const forwarding = request(new URL(client.url, upstream), { method: client.method, headers: client.headers }, response => {
      observe?.(response.statusCode, response.headers);
      downstream.writeHead(response.statusCode, response.headers);
      response.on('error', () => downstream.destroy());
      response.pipe(downstream);
    });
    forwarding.on('error', () => {
      if (!downstream.headersSent) downstream.writeHead(502);
      downstream.end();
    });
    downstream.on('close', () => { if (!downstream.writableFinished) forwarding.destroy(); });
    client.pipe(forwarding);
  });
}

function assertLoopback(upstream) {
  if (new URL(upstream).hostname !== host) throw new Error('Expected an isolated loopback upstream');
}

export async function captureNativeMedia(cdp, origin, observations) {
  const requests = new Map();
  const events = ['playerCreated', 'playersCreated', 'playerEventsAdded', 'playerPropertiesChanged', 'playerErrorsRaised'];
  for (const event of events) cdp.on('Media.' + event, message => {
    observations.players.push({ event, delivered: now(), ...message });
  });
  cdp.on('Network.requestWillBeSent', event => {
    const url = new URL(event.request.url);
    if (url.origin !== origin || !url.pathname.endsWith('.mp4')) return;
    const row = { id: event.requestId, path: url.pathname, at: event.wallTime * 1000, tick: event.timestamp,
      frame: event.frameId, loader: event.loaderId, type: event.type, initiator: event.initiator.type,
      range: Object.entries(event.request.headers).find(([name]) => name.toLowerCase() === 'range')?.[1],
      chunks: [], document: event.documentURL };
    requests.set(event.requestId, row);
    observations.requests.push(row);
  });
  cdp.on('Network.responseReceived', ({ requestId, timestamp, response }) => {
    const row = requests.get(requestId);
    if (!row) return;
    row.status = response.status;
    row.headersAt = row.at + (timestamp - row.tick) * 1000;
    row.worker = response.fromServiceWorker;
    row.diskCache = response.fromDiskCache;
    row.contentRange = Object.entries(response.headers).find(([name]) => name.toLowerCase() === 'content-range')?.[1];
  });
  cdp.on('Network.requestServedFromCache', ({ requestId }) => {
    const row = requests.get(requestId);
    if (row) row.cache = true;
  });
  cdp.on('Network.dataReceived', ({ requestId, timestamp, dataLength }) => {
    const row = requests.get(requestId);
    if (row) row.chunks.push([row.at + (timestamp - row.tick) * 1000, dataLength]);
  });
  for (const event of ['loadingFinished', 'loadingFailed']) cdp.on('Network.' + event, message => {
    const row = requests.get(message.requestId);
    if (!row) return;
    Object.assign(row, { ended: row.at + (message.timestamp - row.tick) * 1000, outcome: event,
      cancelled: message.canceled, error: message.errorText });
  });
  await cdp.send('Media.enable');
}

export async function activeBackendNode(cdp) {
  const { root } = await cdp.send('DOM.getDocument', { depth: 0 });
  const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId,
    selector: 'video[data-testid="preview-media"]' });
  if (!nodeId) return null;
  const { node } = await cdp.send('DOM.describeNode', { nodeId, depth: 0 });
  return node.backendNodeId;
}

export function continuationTrace() {
  return { requests: [], players: [], server: [], backend: {} };
}
