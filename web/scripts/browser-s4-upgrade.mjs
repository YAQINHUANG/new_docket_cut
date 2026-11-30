import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { createRequire } from 'node:module';
import { spawn, execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { join, relative, sep } from 'node:path';
import { copyFile, mkdir, open, readFile, readdir, stat, symlink, unlink, utimes, writeFile } from 'node:fs/promises';
import { performance } from 'node:perf_hooks';
import { wait, waitForPageCondition } from './s4-upgrade-wait.mjs';
import { checkDynamicRoutes, checkEntryEviction, checkWorkerValidators, startLoopbackProxy } from './s4-pwa-boundaries.mjs';

const run = promisify(execFile);
const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const { S4_ORIGIN: origin, S4_OUT: out, S4_BASELINE: baseline, S4_CANDIDATE: candidate, S4_FIXTURES: fixtures } = process.env;
const url = new URL(origin);
assert.equal(url.hostname, '127.0.0.1');
assert(out && baseline && candidate && fixtures);
const backendPort = process.env.S4_BACKEND_PORT;
const boundaries = process.env.S4_PWA_BOUNDARIES === '1';
if (backendPort) assert(/^\d+$/.test(backendPort) && backendPort !== url.port);
const projects = '/api/projects';
const name = 'S4 upgrade synthetic';
const upgradeTimeout = 30000;
const cdpOrigin = process.env.S4_CDP_ORIGIN;
const headed = Boolean(cdpOrigin);
if (cdpOrigin) assert.equal(new URL(cdpOrigin).hostname, '127.0.0.1');
const options = { executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium', args: ['--no-sandbox', '--disable-dev-shm-usage'] };
if (boundaries && !headed) options.args.push('--log-net-log=' + join(out, 'netlog.json'));
// Playwright normally emulates focus on every managed page. The dedicated
// headed browser keeps its original window/tab visibility for this suite.
const browser = cdpOrigin ? await chromium.connectOverCDP(cdpOrigin, { noDefaults: true }) : await chromium.launch(options);
const context = headed ? browser.contexts()[0] : await browser.newContext({ viewport: { width: 1050, height: 920 } });
const page = context.pages()[0] ?? await context.newPage();
const elapsed = (since) => Math.round(performance.now() - since);
const digest = data => createHash('sha256').update(data).digest('hex');
const evidence = { version: browser.version(), baseline: {}, candidate: {}, errors: [], traffic: [] };
let stage = 'prepare', pid;
let server;
let proxy;
const serverCwd = out;
const dist = join(out, 'web', 'dist');
const cfgPath = join(out, 'config.yaml');
const data = join(out, 'data');
const media = join(out, 'media');
async function stopServer() {
  if (!server) return;
  const child = server;
  server = undefined;
  if (child.exitCode !== null) return;
  await new Promise(resolve => {
    child.once('exit', resolve);
    child.kill();
  });
}
async function startServer(build, label) {
  await stopServer();
  await unlink(dist).catch(error => { if (error.code !== 'ENOENT') throw error; });
  await symlink(join(build, 'dist'), dist);
  const log = await open(join(out, 'server-' + label + '.log'), 'w');
  server = spawn(join(build, 'server'), { cwd: serverCwd, env: { ...process.env, CONFIG: cfgPath }, stdio: ['ignore', log.fd, log.fd] });
  await log.close();
  await wait(async () => {
    if (server.exitCode !== null) throw Error('local server exited ' + server.exitCode);
    return (await fetch(origin + '/health').catch(() => null))?.ok;
  }, 'healthy localhost server');
  const assets = await readdir(join(build, 'dist', 'assets'));
  const entry = assets.find(file => /^index-.*\.js$/.test(file));
  const library = assets.find(file => /^SourceLibrary-.*\.js$/.test(file));
  const lazyExport = assets.find(file => /^ExportPage-.*\.js$/.test(file));
  const worker = await readFile(join(build, 'dist', 'sw.js'));
  const cacheName = worker.toString().match(/\bconst CACHE_NAME = '([^']+)'/)?.[1];
  assert(cacheName, label + ' worker cache name');
  const response = await fetch(origin + '/sw.js', { signal: AbortSignal.timeout(3000) });
  const deliveredWorker = digest(Buffer.from(await response.arrayBuffer()));
  evidence[label] = {
    entry, library, lazyExport, cacheName, worker: digest(worker),
    workerHTTP: {
      status: response.status, lastModified: response.headers.get('last-modified'), etag: response.headers.get('etag'),
      cacheControl: response.headers.get('cache-control'), modified: (await stat(join(build, 'dist', 'sw.js'))).mtime.toISOString(),
      sha256: deliveredWorker,
    },
  };
  assert.equal(response.status, 200, label + ' worker HTTP status');
  assert.equal(deliveredWorker, evidence[label].worker, label + ' worker bytes served');
}
const login = async tab => {
  await tab.getByPlaceholder('用户名').fill('s3');
  await tab.getByPlaceholder('密码').fill('s3-local-test');
  await tab.getByRole('button', { name: '登录', exact: true }).click();
  await tab.getByPlaceholder('新项目名').waitFor();
};
async function read(client, path) {
  const response = await client.get(origin + path);
  assert(response.ok(), path + ' ' + response.status());
  return response.json();
}
async function makeProject(tab, client, projectName) {
  await tab.getByPlaceholder('新项目名').fill(projectName);
  await tab.getByRole('button', { name: '新建', exact: true }).click();
  await tab.getByText(projectName, { exact: true }).click();
  return (await read(client, projects)).projects.find(project => project.name === projectName).id;
}
const openProject = tab => tab.getByText(name, { exact: true }).click();
const assetURL = name => '/assets/' + name;
const checkAssets = tab => tab.locator('script[src]').evaluateAll(nodes => nodes.map(node => node.getAttribute('src')));
async function ageSyntheticMedia(path) {
  const inside = relative(data, path);
  assert(inside.startsWith('proxy' + sep) || inside.startsWith('export' + sep));
  const aged = new Date('2024-01-02T00:00:00Z');
  await utimes(path, aged, aged);
}

function waitForController(tab, label, previous = null) {
  const installCache = label === 'candidate' ? evidence.candidate.cacheName : null;
  const entry = assetURL(evidence[label].entry);
  return wait(async () => {
    const state = await tab.evaluate(async ({ previous, installCache, entry }) => {
      const registration = await navigator.serviceWorker.getRegistration();
      const controller = navigator.serviceWorker.controller;
      const cachedEntry = installCache && await caches.match(entry, { cacheName: installCache });
      return {
        controller: controller?.state ?? null,
        active: registration?.active?.state ?? null,
        installing: registration?.installing?.state ?? null,
        waiting: registration?.waiting?.state ?? null,
        controlsPage: !!controller && controller === registration?.active,
        stillOldController: !!previous && controller === previous,
        installCache,
        cachedEntryStatus: cachedEntry?.status ?? null,
      };
    }, { previous, installCache, entry });
    evidence[label].lastControlCheck = state;
    if (state.controller !== 'activated' || !state.controlsPage || state.stillOldController) return false;
    if (installCache && state.cachedEntryStatus !== 200) return false;
    return state;
  }, label + ' Service Worker must be active and control the page', upgradeTimeout);
}

try {
  await mkdir(join(out, 'web'));
  await mkdir(data);
  await mkdir(media);
  await copyFile(join(fixtures, 'S4-long.mp4'), join(media, 'S4-long.mp4'));
  const sample = await readFile(join(media, 'S4-long.mp4'));
  evidence.fixture = { path: 'S4-long.mp4', sha256: digest(sample), bytes: sample.length };
  await writeFile(cfgPath, `server:
  addr: "127.0.0.1:${backendPort || url.port}"
  data_dir: "${data}"
  media_roots: ["${media}"]
auth:
  username: "s3"
  password_hash: '$2a$10$8a/WQ2TKHkUEvAmvIpff4O/zM6uVqgNyKKMGfMeFY87I.zIkBFmjS'
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 25
`);

  stage = 'older build navigation';
  if (backendPort) {
    evidence.proxy = { workerResponses: [], webSocketUpgrades: 0 };
    proxy = await startLoopbackProxy(url, backendPort, evidence.proxy, () => stage);
  }
  await startServer(baseline, 'baseline');
  context.on('response', response => {
    const resource = new URL(response.url());
    const path = resource.pathname;
    if (resource.origin === origin && (path === '/' || path === '/sw.js' || path.startsWith('/assets/'))) {
      evidence.traffic.push({
        stage, path, status: response.status(), worker: response.fromServiceWorker(), resource: response.request().resourceType(),
      });
    }
  });
  await page.goto(origin);
  assert((await checkAssets(page)).includes(assetURL(evidence.baseline.entry)));
  stage = 'old Service Worker activation and control';
  evidence.baseline.control = await waitForController(page, 'baseline');
  const oldController = await page.evaluateHandle(() => navigator.serviceWorker.controller);

  stage = 'older project setup and old warm cache';
  await login(page);
  pid = await makeProject(page, context.request, name);
  await page.getByTestId('tab-src').click();
  await page.locator('input[type=file]').first().setInputFiles(join(media, 'S4-long.mp4'));
  const ready = await wait(async () => {
    const response = await read(context.request, `${projects}/${pid}/sources`);
    return response.sources?.[0]?.status === 'ready' && response.sources[0];
  }, 'real long proxy generation', 150000);
  if (boundaries) await ageSyntheticMedia(ready.proxy_path);
  await page.getByRole('button', { name: '追加到末尾', exact: true }).click();
  await wait(async () => (await read(context.request, `${projects}/${pid}/clips`)).clips.length === 1, 'one persisted clip');
  const oldWarmed = assetURL(evidence.baseline.library);
  const oldMissing = assetURL(evidence.baseline.lazyExport);
  const oldWarmSha = digest(await readFile(join(baseline, 'dist', oldWarmed)));
  const warmCache = await page.evaluate(async ({ cacheName, warm, cold }) => {
    const response = await caches.match(warm, { cacheName });
    return {
      status: response?.status ?? null,
      bytes: response ? Array.from(new Uint8Array(await response.arrayBuffer())) : null,
      coldCached: !!(await caches.match(cold)),
    };
  }, { cacheName: evidence.baseline.cacheName, warm: oldWarmed, cold: oldMissing });
  evidence.baseline.warmCache = { status: warmCache.status, sha256: warmCache.bytes && digest(Buffer.from(warmCache.bytes)), coldCached: warmCache.coldCached };
  assert.equal(warmCache.status, 200, 'old warm chunk in the old worker cache');
  assert.equal(evidence.baseline.warmCache.sha256, oldWarmSha, 'old cached chunk bytes match the baseline build');
  assert.equal(warmCache.coldCached, false, 'old cold chunk has not been cached');
  evidence.baseline.project = { id: pid, width: ready.width, height: ready.height, durationSec: ready.duration_sec, oldWarmed, oldMissing };
  await page.getByTestId('tab-cut').click();
  await page.evaluate(() => caches.open('s4-unrelated-acceptance-cache'));
  const expiredCaches = ['v5.37-pwa-20260727', 'v5.38-pwa-20260727'];
  if (boundaries) {
    evidence.baseline.cacheKeysBeforeUpgrade = await page.evaluate(async ({ keys, warm, oldName }) => {
      const response = await caches.match(warm, { cacheName: oldName });
      for (const key of keys) await (await caches.open(key)).put(warm, response.clone());
      return caches.keys();
    }, { keys: expiredCaches, warm: oldWarmed, oldName: evidence.baseline.cacheName });
    assert(expiredCaches.every(key => evidence.baseline.cacheKeysBeforeUpgrade.includes(key)));
  }

  stage = 'candidate update at the same origin';
  await startServer(candidate, 'candidate');
  assert.notEqual(evidence.baseline.entry, evidence.candidate.entry);
  assert.notEqual(evidence.baseline.worker, evidence.candidate.worker);
  assert.notEqual(evidence.baseline.cacheName, evidence.candidate.cacheName);
  if (boundaries) await checkWorkerValidators(origin, evidence, digest);
  const directWarm = await context.request.get(origin + oldWarmed);
  const directCold = await context.request.get(origin + oldMissing);
  evidence.upgrade = { directWarmed: directWarm.status(), directMissing: directCold.status() };
  assert.equal(directWarm.status(), 404);
  assert.equal(directCold.status(), 404);

  stage = 'candidate Service Worker activation and control';
  await page.evaluate(async () => {
    const registration = await navigator.serviceWorker.getRegistration();
    await registration.update();
  });
  evidence.candidate.control = await waitForController(page, 'candidate', oldController);
  await oldController.dispose();

  stage = 'old warm chunk fallback through candidate worker';
  evidence.upgrade.warmBeforeNavigation = await waitForPageCondition(page, async path => {
    const response = await fetch(path, { cache: 'reload', signal: AbortSignal.timeout(2000) }).catch(() => null);
    if (response?.status !== 200) return false;
    const checksum = await crypto.subtle.digest('SHA-256', await response.arrayBuffer());
    const sha256 = Array.from(new Uint8Array(checksum), byte => byte.toString(16).padStart(2, '0')).join('');
    return { status: response.status, sha256 };
  }, oldWarmed, 'candidate worker must serve the old warm chunk', upgradeTimeout);
  assert.equal(evidence.upgrade.warmBeforeNavigation.sha256, oldWarmSha, 'old fallback chunk bytes match the baseline build');

  stage = 'candidate first new-tab navigation';
  const candidateNavigation = await context.newPage();
  const navStarted = performance.now();
  const navigation = evidence.candidate.navigation = {};
  if (boundaries) {
    navigation.failures = [];
    candidateNavigation.on('requestfailed', req => {
      if (stage !== 'candidate first new-tab navigation') return;
      const target = new URL(req.url());
      if (target.origin === origin && (target.pathname === '/' || target.pathname.startsWith('/assets/'))) {
        navigation.failures.push({ path: target.pathname, elapsedMs: elapsed(navStarted), error: req.failure()?.errorText });
      }
    });
  }
  candidateNavigation.on('framenavigated', frame => {
    if (frame === candidateNavigation.mainFrame() && navigation.commitMs === undefined) {
      navigation.commitMs = elapsed(navStarted);
    }
  });
  candidateNavigation.once('domcontentloaded', () => { navigation.domContentLoadedMs = elapsed(navStarted); });
  candidateNavigation.once('load', () => { navigation.loadMs = elapsed(navStarted); });
  const navigationResponse = await candidateNavigation.goto(origin, { waitUntil: 'load', timeout: upgradeTimeout });
  navigation.status = navigationResponse.status();
  navigation.fromWorker = navigationResponse.fromServiceWorker();
  assert.equal(navigation.status, 200);
  assert(navigation.fromWorker);
  assert((await checkAssets(candidateNavigation)).includes(assetURL(evidence.candidate.entry)));
  navigation.entry = evidence.candidate.entry;
  navigation.control = await waitForController(candidateNavigation, 'candidate');
  stage = 'candidate login and old tab recovery';
  await login(candidateNavigation);
  await candidateNavigation.getByText(name, { exact: true }).waitFor();
  await page.bringToFront();
  const cachedState = await page.evaluate(async ([warm, cold]) => ({
    cached: (await fetch(warm, { cache: 'reload' })).status,
    missing: (await fetch(cold, { cache: 'reload' })).status,
    keys: await caches.keys(),
  }), [oldWarmed, oldMissing]);
  assert.equal(cachedState.cached, 200);
  assert.equal(cachedState.missing, 404);
  assert(cachedState.keys.includes('s4-unrelated-acceptance-cache'));
  Object.assign(evidence.upgrade, cachedState);
  if (boundaries) {
    assert(cachedState.keys.includes(evidence.baseline.cacheName));
    assert(cachedState.keys.includes(evidence.candidate.cacheName));
    assert(expiredCaches.every(key => !cachedState.keys.includes(key)));
  }
  await page.getByTestId('tab-export').click();
  await page.getByRole('button', { name: '刷新页面', exact: true }).waitFor();
  await page.getByRole('button', { name: '刷新页面', exact: true }).click();
  await openProject(page);
  await page.getByTestId('tab-cut').click();
  evidence.upgrade.oldTabRecovered = (await checkAssets(page)).includes(assetURL(evidence.candidate.entry));
  assert.equal(evidence.upgrade.oldTabRecovered, true);

  stage = 'offline read-only and fresh offline shell';
  const apiPath = `${projects}/${pid}/clips`;
  const mediaPath = `/files/proxy/${ready.id}.mp4`;
  const duration = page.getByLabel('定格秒数');
  await duration.fill('1.25');
  const saved = await read(context.request, apiPath);
  assert.equal(saved.clips.length, 1);
  await context.setOffline(true);
  const offline = page.getByText('网络已断开 · 只读模式', { exact: true });
  await offline.waitFor();
  const split = page.getByRole('button', { name: '分割当前片段', exact: true });
  assert(await split.isDisabled());
  assert.equal(await duration.inputValue(), '1.25');
  const fresh = await context.newPage();
  const shell = await fresh.goto(origin);
  assert.equal(shell.status(), 200);
  assert(shell.fromServiceWorker());
  await fresh.getByText('网络错误，无法验证登录状态', { exact: true }).waitFor();
  const noDynamic = await fresh.evaluate(async paths => Promise.all(paths.map(async path => ({
    path, cached: await caches.match(new URL(path, location.origin).href).then(Boolean),
    online: await fetch(path).then(response => response.ok).catch(() => false),
  }))), [projects, apiPath, mediaPath, '/exports/1.mp4']);
  const noOfflineDynamic = noDynamic.every(route => !route.cached && !route.online);
  if (!boundaries) assert(noOfflineDynamic);
  await context.setOffline(false);
  await offline.waitFor({ state: 'hidden' });
  assert.equal(await duration.inputValue(), '1.25');
  await fresh.getByRole('button', { name: '重试', exact: true }).click();
  await fresh.getByText(name, { exact: true }).waitFor();
  assert.deepEqual((await read(context.request, apiPath)).clips, saved.clips);
  evidence.offline = { readOnly: true, unsavedDurationInput: await duration.inputValue(), shell: shell.status(), noDynamic, reconnect: true, clipId: saved.clips[0].id };
  if (boundaries && !noOfflineDynamic) {
    evidence.errors.push({ stage, message: 'a dynamic route returned a response from the offline shell', noDynamic });
    process.exitCode = 1;
  }
  await fresh.close();
  await page.bringToFront();

  stage = '60-second 1080p/H.264 export from the upgraded editor';
  await page.getByTestId('tab-export').click();
  await page.getByLabel('分辨率').selectOption('1080p');
  await page.getByLabel('编码').selectOption('libx264');
  const start = performance.now();
  let latest;
  const progress = [];
  await page.getByRole('button', { name: '开始导出', exact: true }).click();
  const exported = await wait(async () => {
    const row = await read(context.request, `${projects}/${pid}/export`);
    const snapshot = [row.status, row.progress, row.export_id];
    if (JSON.stringify(snapshot) !== latest) {
      latest = JSON.stringify(snapshot);
      progress.push({ elapsedMs: elapsed(start), state: row.status, progress: row.progress, exportId: row.export_id });
    }
    if (row.status === 'failed') throw Error(JSON.stringify(row));
    return row.status === 'done' && row;
  }, 'one minute software export', 180000);
  const wallMs = elapsed(start);
  assert(progress.some(sample => sample.state === 'running'));
  if (boundaries) {
    assert(/^\/files\/export\/\d+\.mp4$/.test(exported.file));
    await ageSyntheticMedia(join(data, exported.file.slice('/files/'.length)));
  }
  const outputVideo = page.locator('video[src*="/files/export/"]').first();
  await outputVideo.waitFor();
  await outputVideo.evaluate(video => video.play());
  await wait(() => outputVideo.evaluate(video => video.currentTime > 0.25), 'real exported video plays');
  const played = await outputVideo.evaluate(video => ({ time: video.currentTime, duration: video.duration, width: video.videoWidth, height: video.videoHeight }));
  const response = await context.request.get(origin + exported.file);
  assert(response.ok());
  const bytes = await response.body();
  const outputFile = join(out, 's4-export.mp4');
  await writeFile(outputFile, bytes);
  const probe = JSON.parse((await run('ffprobe', ['-v', 'error', '-show_streams', '-of', 'json', outputFile])).stdout);
  const [video, audio] = probe.streams;
  assert.deepEqual([video.codec_name, video.width, video.height, +video.nb_frames], ['h264', 1920, 1080, 1500]);
  assert.equal(audio.codec_name, 'aac');
  assert(Math.abs(+video.duration - +audio.duration) < 0.04);
  const rgb = await Promise.all([10, 30, 50].map(async timestamp => {
    const args = ['-v', 'error', '-ss', String(timestamp), '-i', outputFile, '-frames:v', '1',
      '-vf', 'crop=2:2:(iw-2)/2:(ih-2)/2,scale=1:1,format=rgb24', '-threads', '1', '-f', 'rawvideo', '-'];
    return [...(await run('ffmpeg', args, { encoding: 'buffer' })).stdout];
  }));
  assert(rgb[0][0] > 200 && rgb[0][1] > 200 && rgb[0][2] < 60);
  assert(rgb[1][0] < 60 && rgb[1][1] > 200 && rgb[1][2] > 200);
  assert(rgb[2][0] > 200 && rgb[2][1] < 60 && rgb[2][2] > 200);
  const pcm = (await run('ffmpeg', ['-v', 'error', '-ss', '30', '-i', outputFile, '-vn', '-t', '0.2', '-ar', '48000', '-ac', '1', '-f', 's16le', '-'], { encoding: 'buffer' })).stdout;
  let crossings = 0;
  let energy = 0;
  for (let offset = 2; offset < pcm.length; offset += 2) {
    const value = pcm.readInt16LE(offset);
    energy += value * value;
    if (pcm.readInt16LE(offset - 2) < 0 && value >= 0) crossings++;
  }
  const toneHz = crossings / 0.2;
  const rms = Math.sqrt(2 * energy / pcm.length);
  assert(toneHz > 640 && toneHz < 680 && rms > 100);
  evidence.export = { wallMs, progress, bytes: bytes.length, sha256: digest(bytes), played, rgb, toneHz, rms,
    duration: [video.duration, audio.duration], video: [video.codec_name, video.width, video.height, video.avg_frame_rate, +video.nb_frames],
    audio: [audio.codec_name, audio.sample_rate, audio.channels], encoder: video.tags?.encoder };

  if (boundaries) {
    stage = 'authenticated dynamic routes and isolated browser sessions';
    try {
      await checkDynamicRoutes({ evidence, browser, context, page, candidateNavigation, origin, projects, pid,
        paths: [projects, apiPath, `${projects}/${pid}/export`, mediaPath, exported.file],
        waitForController, login, makeProject, read,
      });
    } catch (error) {
      evidence.errors.push({ stage, stack: error.stack });
      console.error(error);
      process.exitCode = 1;
    }
    stage = 'real Chromium Cache Storage entry eviction';
    try {
      await checkEntryEviction(page, context, origin, evidence, assetURL(evidence.candidate.entry));
    } catch (error) {
      evidence.errors.push({ stage, stack: error.stack });
      console.error(error);
      process.exitCode = 1;
    }
  }

  stage = 'S2 authoritative recovery through a lost acknowledgement';
  const historyContext = await browser.newContext({ serviceWorkers: 'block' });
  const historyPage = await historyContext.newPage();
  await historyPage.goto(origin);
  await login(historyPage);
  const historyPid = await makeProject(historyPage, historyContext.request, 'S4 local history');
  const historyProject = `${projects}/${historyPid}`;
  const aspect = historyPage.getByLabel('输出比例', { exact: true });
  await aspect.selectOption('4:3');
  await wait(async () => (await read(historyContext.request, historyProject + '/clips')).aspect_ratio === '4:3', 'saved edit');
  let confirmedOnServer, heldReads = 0, undoPosts = 0, permitReceipt = false;
  await historyPage.route(request => request.pathname === historyProject + '/undo', async route => {
    if (route.request().method() !== 'POST') return route.continue();
    undoPosts++;
    const response = await route.fetch();
    assert(response.ok());
    confirmedOnServer = await response.json();
    await route.abort('connectionreset');
  });
  await historyPage.route(request => request.pathname === historyProject + '/clips', async route => {
    const operation = new URL(route.request().url()).searchParams.get('operation_id');
    if (!operation || permitReceipt) return route.continue();
    heldReads++;
    await route.abort('connectionreset');
  });
  await historyPage.getByRole('button', { name: '撤销', exact: true }).click();
  const retry = historyPage.getByRole('button', { name: '继续确认历史操作', exact: true });
  await retry.waitFor();
  const protectedPreview = historyPage.getByTestId('preview-area');
  assert.equal(await protectedPreview.getAttribute('inert'), '');
  assert.equal(confirmedOnServer.aspect_ratio, '16:9');
  assert.equal((await read(historyContext.request, historyProject + '/clips')).aspect_ratio, '16:9');
  assert(await retry.isVisible());
  permitReceipt = true;
  await retry.click();
  await wait(async () => (await protectedPreview.getAttribute('inert')) === null && (await aspect.inputValue()) === '16:9', 'authoritative receipt released edit lock');
  assert.equal(undoPosts, 1);
  assert(heldReads > 0);
  evidence.history = { originalAspect: '4:3', recoveredAspect: await aspect.inputValue(), undoPosts, heldReads,
    receiptOutcome: confirmedOnServer.receipt?.outcome };
  await historyContext.close();
  if (process.env.S4_EXTENDED === '1') {
    stage = 'real playback and browser tab background/foreground';
    try {
      await page.bringToFront();
      await page.getByTestId('tab-cut').click();
      const media = page.getByTestId('preview-media');
      const clock = () => media.evaluate(video => {
        const quality = video.getVideoPlaybackQuality();
        return { hidden: document.hidden, time: video.currentTime, paused: video.paused,
          total: quality.totalVideoFrames, dropped: quality.droppedVideoFrames };
      });
      await page.getByRole('button', { name: '播放', exact: true }).click();
      const startPlay = await wait(async () => {
        const value = await clock();
        return value.time > 3.8 && !value.paused && value;
      }, 'foreground proxy playback');
      const playing = await wait(async () => {
        const value = await clock();
        return value.total - startPlay.total >= 20 && value;
      }, 'real presented frame count');
      const other = await context.newPage();
      try {
        const [tabCDP, otherCDP] = await Promise.all([context.newCDPSession(page), context.newCDPSession(other)]);
        const [editorWindow, otherWindow] = await Promise.all([
          tabCDP.send('Browser.getWindowForTarget'), otherCDP.send('Browser.getWindowForTarget'),
        ]);
        assert.equal(editorWindow.windowId, otherWindow.windowId);
        await other.bringToFront();
        const hidden = await wait(async () => {
          const value = await clock();
          return value.hidden && value;
        }, 'Chromium observed a real hidden document', 4000);
        assert(hidden.paused);
        await other.waitForTimeout(700);
        const stayed = await clock();
        assert(stayed.hidden && stayed.paused);
        assert(Math.abs(stayed.time - hidden.time) < 0.04);
        await page.bringToFront();
        const resumed = await wait(async () => {
          const value = await clock();
          return !value.hidden && !value.paused && value.time >= hidden.time + 0.24 && value;
        }, 'resumed actual playback on the original clip');
        assert(resumed.time < hidden.time + 0.9);
        evidence.tabPlayback = { headed, sameWindow: true, startPlay, playing, hidden, stayed, resumed,
          foregroundFrames: playing.total - startPlay.total, foregroundDropped: playing.dropped - startPlay.dropped,
          resumeDropped: resumed.dropped - stayed.dropped };
      } finally {
        await other.close();
        if (await page.getByRole('button', { name: '暂停', exact: true }).isVisible()) {
          await page.getByRole('button', { name: '暂停', exact: true }).click();
        }
      }
    } catch (error) {
      evidence.errors.push({ stage, stack: error.stack });
      process.exitCode = 1;
    }

    stage = '4K export progressing off the export panel';
    await page.getByTestId('tab-export').click();
    await page.getByLabel('分辨率').selectOption('custom');
    await page.getByLabel('短边像素').fill('2160');
    await page.getByLabel('编码').selectOption('libx264');
    const began = performance.now();
    await page.getByRole('button', { name: '开始导出', exact: true }).click();
    await page.getByTestId('tab-cut').click();
    const statuses = [];
    evidence.export4k = { statuses };
    let prev;
    const monitor = async () => {
      const row = await read(context.request, `${projects}/${pid}/export`);
      if (row.export_id === exported.export_id) return;
      if (row.status === 'failed') throw Error(JSON.stringify(row));
      const pair = [row.status, row.progress];
      if (JSON.stringify(pair) !== prev) {
        prev = JSON.stringify(pair);
        statuses.push({ atMs: elapsed(began), status: row.status, progress: row.progress, id: row.export_id });
      }
      return row;
    };
    const offPanel = await wait(async () => {
      const row = await monitor();
      return row?.status === 'running' && row.progress > 0 && row.progress < 1 && row;
    }, 'actual export progress while video editor is active', 110000);
    await page.getByTestId('tab-export').click();
    evidence.export4k.offPanelProgress = offPanel.progress;
    await page.getByRole('button', { name: '取消当前导出任务，当前进度将丢失', exact: true }).waitFor();
    const finished = await wait(async () => {
      const row = await monitor();
      return row?.status === 'done' && row;
    }, 'completed 4K software export', 150000);
    assert.equal(finished.export_id, offPanel.export_id);
    const download = await context.request.get(origin + finished.file);
    assert(download.ok());
    const resultBytes = await download.body();
    const path4k = join(out, 's4-export-4k.mp4');
    await writeFile(path4k, resultBytes);
    const resultProbe = JSON.parse((await run('ffprobe', ['-v', 'error', '-select_streams', 'v:0', '-show_streams', '-of', 'json', path4k])).stdout).streams[0];
    assert.deepEqual([resultProbe.width, resultProbe.height, resultProbe.codec_name, +resultProbe.nb_frames], [3840, 2160, 'h264', 1500]);
    await run('ffmpeg', ['-v', 'error', '-ss', '30', '-i', path4k, '-frames:v', '1', '-f', 'null', '-']);
    evidence.export4k = { elapsedMs: elapsed(began), id: finished.export_id, statuses, offPanelProgress: offPanel.progress,
      info: [resultProbe.width, resultProbe.height, resultProbe.codec_name, resultProbe.nb_frames],
      bytes: resultBytes.length, sha256: digest(resultBytes) };
  }
  if (proxy) assert(evidence.proxy.webSocketUpgrades > 0);
} catch (error) {
  evidence.errors.push({ stage, stack: error.stack });
  console.error(error);
  process.exitCode = 1;
} finally {
  await writeFile(join(out, 'upgrade.json'), JSON.stringify(evidence, null, 2));
  await browser.close();
  await stopServer();
  if (proxy) await new Promise(resolve => proxy.close(resolve));
}
