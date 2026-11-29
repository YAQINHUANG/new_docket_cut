import assert from 'node:assert/strict';
import { createServer, request } from 'node:http';

// 受控代理只转发到本机。证据只记录 Worker 脚本重新验证相关的字段。
export async function startLoopbackProxy(origin, backendPort, trace, getStage, hooks = {}) {
  const upstreamOptions = incoming => ({
    hostname: '127.0.0.1', port: backendPort, path: incoming.url,
    method: incoming.method, headers: incoming.headers,
  });
  const proxy = createServer((incoming, outgoing) => {
    const target = new URL(incoming.url, origin);
    const path = target.pathname;
    const rejection = hooks.dropRequest?.(incoming.method, target);
    if (rejection) {
      incoming.resume();
      if (typeof rejection === 'number') {
        outgoing.writeHead(rejection);
        outgoing.end();
      } else {
        outgoing.destroy();
      }
      return;
    }
    const validators = path === '/sw.js' && {
      stage: getStage(), method: incoming.method, path,
      ifNoneMatch: incoming.headers['if-none-match'] ?? null,
      ifModifiedSince: incoming.headers['if-modified-since'] ?? null,
    };
    const upstream = request(upstreamOptions(incoming), response => {
      const loss = hooks.dropResponse?.(incoming.method, target, response.statusCode);
      if (loss === 'before headers') {
        response.resume();
        response.on('end', () => outgoing.destroy());
        return;
      }
      if (loss === 'partial body') {
        response.once('data', chunk => {
          outgoing.writeHead(response.statusCode, {
            'Content-Type': response.headers['content-type'],
            'Content-Length': response.headers['content-length'] || 2,
            'Connection': 'close',
          });
          outgoing.end(chunk.subarray(0, 1));
        });
        response.once('end', () => { if (!outgoing.headersSent) outgoing.destroy(); });
        response.resume();
        return;
      }
      if (validators) trace.workerResponses.push({
        ...validators, status: response.statusCode, etag: response.headers.etag ?? null,
        lastModified: response.headers['last-modified'] ?? null,
        cacheControl: response.headers['cache-control'] ?? null,
        contentLength: response.headers['content-length'] ?? null,
      });
      outgoing.writeHead(response.statusCode, response.headers);
      response.pipe(outgoing);
    });
    upstream.on('error', () => {
      if (!outgoing.headersSent) outgoing.writeHead(502);
      outgoing.end();
    });
    outgoing.once('close', () => upstream.destroy());
    incoming.pipe(upstream);
  });
  proxy.on('upgrade', (incoming, socket, head) => {
    const target = new URL(incoming.url, origin);
    if (hooks.rejectUpgrade?.(target)) {
      socket.destroy();
      return;
    }
    const upstream = request(upstreamOptions(incoming));
    socket.on('error', () => upstream.destroy());
    upstream.on('error', () => socket.destroy());
    upstream.on('response', response => {
      hooks.onUpgradeReply?.(target, response.statusCode);
      response.resume();
      socket.end(`HTTP/1.1 ${response.statusCode} ${response.statusMessage}\r\nConnection: close\r\n\r\n`);
    });
    upstream.on('upgrade', (response, connected, upstreamHead) => {
      trace.webSocketUpgrades++;
      hooks.onUpgradeReply?.(target, response.statusCode);
      hooks.onUpgradeSocket?.(target, socket);
      const headers = [];
      for (let i = 0; i < response.rawHeaders.length; i += 2) {
        headers.push(`${response.rawHeaders[i]}: ${response.rawHeaders[i + 1]}`);
      }
      socket.write(`HTTP/1.1 ${response.statusCode} ${response.statusMessage}\r\n${headers.join('\r\n')}\r\n\r\n`);
      socket.write(upstreamHead);
      connected.write(head);
      connected.on('error', () => socket.destroy());
      connected.on('close', () => socket.destroy());
      socket.on('close', () => connected.destroy());
      socket.pipe(connected).pipe(socket);
    });
    upstream.end();
  });
  await new Promise((resolve, reject) => {
    proxy.once('error', reject);
    proxy.listen(Number(origin.port), '127.0.0.1', resolve);
  });
  return proxy;
}

export async function checkWorkerValidators(origin, evidence, digest) {
  const expectedETag = `"${evidence.candidate.worker}"`;
  const old = evidence.baseline.workerHTTP;
  const headers = { 'If-Modified-Since': old.lastModified ?? new Date(old.modified).toUTCString() };
  if (old.etag) headers['If-None-Match'] = old.etag;
  assert(Date.parse(evidence.candidate.workerHTTP.modified) < Date.parse(headers['If-Modified-Since']));
  const changed = await fetch(origin + '/sw.js', { headers });
  const unchanged = await fetch(origin + '/sw.js', { headers: { ...headers, 'If-None-Match': expectedETag } });
  evidence.revalidation = {
    request: headers,
    changed: { status: changed.status, etag: changed.headers.get('etag'), lastModified: changed.headers.get('last-modified'),
      cacheControl: changed.headers.get('cache-control'), sha256: digest(Buffer.from(await changed.arrayBuffer())) },
    unchanged: { status: unchanged.status, bytes: (await unchanged.arrayBuffer()).byteLength },
  };
  assert.deepEqual(evidence.revalidation.changed, { status: 200, etag: expectedETag, lastModified: null,
    cacheControl: 'no-cache', sha256: evidence.candidate.worker });
  assert.deepEqual(evidence.revalidation.unchanged, { status: 304, bytes: 0 });
}

function sampleDynamicRoutes(tab, paths) {
  return tab.evaluate(async routes => Promise.all(routes.map(async ({ path, range }) => {
    const cached = Boolean(await caches.match(path));
    try {
      const response = await fetch(path, { headers: range ? { Range: 'bytes=0-127' } : {} });
      await response.arrayBuffer();
      return { path, range, status: response.status, cacheControl: response.headers.get('cache-control'),
        contentRange: response.headers.get('content-range'), cached, cachedAfter: Boolean(await caches.match(path)) };
    } catch {
      return { path, range, status: null, cached, cachedAfter: Boolean(await caches.match(path)) };
    }
  })), paths);
}

export async function checkDynamicRoutes({
  evidence, browser, context, page, candidateNavigation, origin, projects, pid, paths,
  waitForController, login, makeProject, read,
}) {
  const dynamic = evidence.dynamic = {};
  const routes = paths.map(path => ({ path, range: false })).concat(
    paths.filter(path => path.startsWith('/files/')).map(path => ({ path, range: true })),
  );
  const online = [200, 200, 200, 200, 200, 206, 206];
  function verify(rows, statuses) {
    assert.deepEqual(rows.map(row => row.status), statuses);
    assert(rows.every(row => !row.cached && !row.cachedAfter));
  }
  dynamic.authenticated = await sampleDynamicRoutes(page, routes);
  verify(dynamic.authenticated, online);
  assert(dynamic.authenticated.filter(row => row.range).every(row => /^bytes 0-127\/\d+$/.test(row.contentRange)));
  await context.setOffline(true);
  try {
    dynamic.offline = await sampleDynamicRoutes(page, routes);
  } finally {
    await context.setOffline(false);
  }

  const independent = await browser.newContext();
  try {
    const other = await independent.newPage();
    await other.goto(origin);
    await other.getByPlaceholder('用户名').waitFor();
    await waitForController(other, 'candidate');
    dynamic.independentBeforeLogin = await sampleDynamicRoutes(other, routes);
    verify(dynamic.independentBeforeLogin, routes.map(() => 401));
    await login(other);
    const otherPid = await makeProject(other, independent.request, 'S4 independent empty synthetic project');
    assert.notEqual(otherPid, pid);
    const otherClips = (await read(independent.request, `${projects}/${otherPid}/clips`)).clips;
    const duration = other.getByLabel('定格秒数');
    await duration.waitFor();
    dynamic.independentProject = { id: otherPid, clips: otherClips.length, duration: await duration.inputValue() };
    assert.equal(dynamic.independentProject.clips, 0);
    assert.equal(dynamic.independentProject.duration, '0.5');
    await candidateNavigation.getByRole('button', { name: '退出', exact: true }).click();
    await candidateNavigation.getByPlaceholder('用户名').waitFor();
    dynamic.afterLogout = await sampleDynamicRoutes(page, routes);
    dynamic.independentAfterLogout = await sampleDynamicRoutes(other, routes);
    await candidateNavigation.reload();
    await candidateNavigation.getByPlaceholder('用户名').waitFor();
    dynamic.reloadShowsLogin = true;
    verify(dynamic.afterLogout, routes.map(() => 401));
    verify(dynamic.independentAfterLogout, online);
    verify(dynamic.offline, routes.map(() => null));
  } finally {
    await independent.close();
  }
}

export async function checkEntryEviction(page, context, origin, evidence, entry) {
  const eviction = evidence.eviction = await page.evaluate(async ({ entry, cacheName }) => {
    const cache = await caches.open(cacheName);
    const before = (await cache.keys()).length;
    const statuses = [];
    const asset = i => entry + '?s4-cache-pressure=' + i;
    for (let i = 0; i < 105; i++) {
      const response = await fetch(asset(i), { cache: 'reload' });
      statuses.push(response.status);
      await response.arrayBuffer();
    }
    const entries = (await cache.keys()).map(req => new URL(req.url));
    const shell = await cache.match('/');
    const html = new DOMParser().parseFromString(await shell.text(), 'text/html');
    const bootAssets = await Promise.all([...html.querySelectorAll('script[src^="/assets/"], link[href^="/assets/"]')].map(async node => {
      const path = node.getAttribute('src') ?? node.getAttribute('href');
      return { path, status: (await cache.match(path))?.status ?? null };
    }));
    return { before, statuses, staticEntries: entries.filter(url => url.pathname.startsWith('/assets/')).length,
      shell: shell.status, bootAssets, firstRetained: Boolean(await cache.match(asset(0))),
      latestRetained: Boolean(await cache.match(asset(104))), cacheNames: await caches.keys() };
  }, { entry, cacheName: evidence.candidate.cacheName });
  assert(eviction.statuses.every(status => status === 200));
  assert.equal(eviction.staticEntries, 100);
  assert.equal(eviction.shell, 200);
  assert.equal(eviction.firstRetained, false);
  assert.equal(eviction.latestRetained, true);
  assert(eviction.cacheNames.includes(evidence.baseline.cacheName));
  assert(eviction.cacheNames.includes('s4-unrelated-acceptance-cache'));

  const cdp = await context.newCDPSession(page);
  await cdp.send('Network.clearBrowserCache');
  await cdp.detach();
  eviction.httpCacheCleared = true;
  await context.setOffline(true);
  const offlinePage = await context.newPage();
  try {
    const response = await offlinePage.goto(origin);
    eviction.offlineNavigation = { status: response.status(), fromWorker: response.fromServiceWorker() };
    eviction.offlineNavigation.startsApp = await offlinePage.getByText('网络错误，无法验证登录状态', { exact: true })
      .waitFor({ timeout: 5000 }).then(() => true, () => false);
  } finally {
    await context.setOffline(false);
    await offlinePage.close();
  }
  assert(eviction.bootAssets.some(row => row.path === entry));
  assert(eviction.bootAssets.every(row => row.status === 200), 'offline shell must retain its entry assets');
  assert.deepEqual(eviction.offlineNavigation, { status: 200, fromWorker: true, startsApp: true });
}
