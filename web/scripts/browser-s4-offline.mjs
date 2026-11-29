import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createRequire } from 'node:module';
import { access, copyFile, mkdir, open, readFile, symlink, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { startLoopbackProxy } from './s4-pwa-boundaries.mjs';
import { wait } from './s4-upgrade-wait.mjs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE || 'playwright-core');
const { S4_ORIGIN, S4_BACKEND_PORT, S4_OUT: out, S4_BUILD: build, S4_FIXTURE: fixture } = process.env;
const origin = new URL(S4_ORIGIN);
assert.equal(origin.hostname, '127.0.0.1');
assert(/^\d+$/.test(S4_BACKEND_PORT) && S4_BACKEND_PORT !== origin.port);
assert(out && build && fixture);
const projects = '/api/projects';
const mediaFile = 'S4-offline-synthetic.mp4';
const retryDelays = [1000, 2000, 4000, 8000, 16000, 30000, 30000, 30000, 30000, 30000];
const replyLoss = process.env.S4_LOSS_BEFORE_HEADERS === '1' ? 'before headers' : 'partial body';
const evidence = { errors: [], transport: [], progress: {}, health: [], history: {} };
const proxyTrace = { workerResponses: [], webSocketUpgrades: 0 };
const sockets = new Map();
const delayRelease = join(out, 'release-transcode');
const transcodeEntered = join(out, 'transcode-started');
let stage = 'prepare';
let cutProgress = false;
let lostHistory = null;
let browser, proxy, server;

function eventsOf(kind, project) {
  return evidence.transport.filter(row => row.kind === kind && row.project === project);
}

async function read(client, path) {
  const response = await client.get(new URL(path, origin).href);
  assert.equal(response.status(), 200, path);
  return response.json();
}

async function login(page) {
  await page.goto(origin.href);
  await page.getByPlaceholder('用户名').fill('s3');
  await page.getByPlaceholder('密码').fill('s3-local-test');
  await page.getByRole('button', { name: '登录', exact: true }).click();
  await page.getByPlaceholder('新项目名').waitFor();
}

async function makeProject(page, context, name) {
  await page.getByPlaceholder('新项目名').fill(name);
  await page.getByRole('button', { name: '新建', exact: true }).click();
  await page.getByText(name, { exact: true }).click();
  return (await read(context.request, projects)).projects.find(project => project.name === name).id;
}

const panel = page => page.getByRole('heading', { name: '素材库', exact: true });
const appendButton = page => page.getByRole('button', { name: '追加到末尾', exact: true });
const hasWorker = page => page.evaluate(() => navigator.serviceWorker.controller?.state === 'activated');
const workerReady = page => wait(() => hasWorker(page), '需要真实 Service Worker 已接管页面');
const sourceRows = (context, project) => read(context.request, `${projects}/${project}/sources`).then(body => body.sources);
const projectClips = (context, project) => read(context.request, `${projects}/${project}/clips`);

async function proveHistory(context, page, project, withWorker) {
  stage = withWorker ? 'S2 authority with Worker' : 'S2 authority without Worker';
  assert.equal(await hasWorker(page), withWorker);
  const basePath = `${projects}/${project}`;
  const aspect = page.getByLabel('输出比例', { exact: true });
  await aspect.selectOption('4:3');
  const before = await wait(async () => {
    const state = await projectClips(context, project);
    return state.aspect_ratio === '4:3' && state;
  }, '保存原始比例');
  const observation = evidence.history[withWorker ? 'withWorker' : 'withoutWorker'] = {
    controller: withWorker, replyLoss, appPosts: 0,
  };
  const observeUndo = req => {
    if (req.method() === 'POST' && new URL(req.url()).pathname === basePath + '/undo') observation.appPosts++;
  };
  page.on('request', observeUndo);
  lostHistory = { basePath, writes: 0, readDrops: 0, allowReceipt: false, status: null };
  const protectedPreview = page.getByTestId('preview-area');
  const retry = page.getByRole('button', { name: '继续确认历史操作', exact: true });
  await page.getByRole('button', { name: '撤销', exact: true }).click();
  await retry.waitFor();
  assert.equal(await protectedPreview.getAttribute('inert'), '');
  assert.equal(lostHistory.status, 200);
  const ordinary = await projectClips(context, project);
  assert.equal(ordinary.aspect_ratio, '16:9');
  assert.equal(BigInt(ordinary.edit_version), BigInt(before.edit_version) + 1n);
  assert(await retry.isVisible(), '普通 GET 返回服务端终态后依然需要权威回执');
  assert.equal(await protectedPreview.getAttribute('inert'), '');
  assert(lostHistory.readDrops > 0);
  const receipt = page.waitForResponse(response => {
    const target = new URL(response.url());
    return target.pathname === basePath + '/clips' && target.searchParams.has('operation_id') && response.status() === 200;
  });
  lostHistory.allowReceipt = true;
  await retry.click();
  const response = await receipt;
  const result = await response.json();
  assert.equal(response.fromServiceWorker(), withWorker);
  assert.equal(result.receipt?.outcome, 'applied');
  assert.equal(result.receipt.edit_version, ordinary.edit_version);
  await wait(async () => await protectedPreview.getAttribute('inert') === null
    && await aspect.inputValue() === '16:9', '只允许权威回执解除编辑锁');
  Object.assign(observation, {
    receiptFromWorker: response.fromServiceWorker(), versionBefore: before.edit_version,
    versionAfter: ordinary.edit_version,
    ordinaryGetLeftLocked: true, aspect: await aspect.inputValue(), receipt: result.receipt.outcome,
    ...lostHistory,
  });
  page.off('request', observeUndo);
  assert.equal(observation.appPosts, 1);
  if (replyLoss === 'partial body') assert.equal(lostHistory.writes, 1);
  lostHistory = null;
}

try {
  const media = join(out, 'media');
  const data = join(out, 'data');
  const config = join(out, 'config.yaml');
  await mkdir(join(out, 'web'));
  await mkdir(media);
  await mkdir(data);
  await symlink(join(build, 'dist'), join(out, 'web/dist'));
  await copyFile(fixture, join(media, mediaFile));
  const sha256 = async path => createHash('sha256').update(await readFile(path)).digest('hex');
  evidence.artifacts = {
    server: await sha256(join(build, 'server')),
    index: await sha256(join(build, 'dist/index.html')),
    worker: await sha256(join(build, 'dist/sw.js')),
    fixture: await sha256(join(media, mediaFile)),
  };
  const ffmpeg = join(out, 'ffmpeg-fixture');
  await writeFile(ffmpeg, `#!/bin/sh
set -eu
: > "$S4_TRANSCODE_ENTERED"
for n in $(seq 1 600); do
  if [ -f "$S4_TRANSCODE_RELEASE" ]; then exec ffmpeg "$@"; fi
  sleep 0.1
done
exit 62
`, { mode: 0o700 });
  await writeFile(config, `server:
  addr: "127.0.0.1:${S4_BACKEND_PORT}"
  data_dir: "${data}"
  media_roots: ["${media}"]
auth:
  username: "s3"
  password_hash: '$2a$10$8a/WQ2TKHkUEvAmvIpff4O/zM6uVqgNyKKMGfMeFY87I.zIkBFmjS'
ffmpeg:
  bin: "${ffmpeg}"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 25
`);
  const log = await open(join(out, 'server.log'), 'w');
  server = spawn(join(build, 'server'), {
    cwd: out, stdio: ['ignore', log.fd, log.fd],
    env: { ...process.env, CONFIG: config, S4_TRANSCODE_ENTERED: transcodeEntered, S4_TRANSCODE_RELEASE: delayRelease },
  });
  await log.close();
  proxy = await startLoopbackProxy(origin, S4_BACKEND_PORT, proxyTrace, () => stage, {
    rejectUpgrade(target) {
      if (!cutProgress || target.pathname !== '/ws/progress') return false;
      evidence.transport.push({ kind: 'transport drop', project: Number(target.searchParams.get('project_id')), stage });
      return true;
    },
    onUpgradeReply(target, status) {
      evidence.transport.push({ kind: 'origin upgrade reply', project: Number(target.searchParams.get('project_id')), status, stage });
    },
    onUpgradeSocket(target, socket) {
      const id = Number(target.searchParams.get('project_id'));
      sockets.set(id, socket);
      socket.once('close', () => {
        if (sockets.get(id) === socket) sockets.delete(id);
        evidence.transport.push({ kind: 'origin socket closed', project: id, stage });
      });
    },
    dropRequest(method, target) {
      if (method !== 'GET' || !lostHistory || lostHistory.allowReceipt ||
        target.pathname !== lostHistory.basePath + '/clips' || !target.searchParams.has('operation_id')) return false;
      lostHistory.readDrops++;
      return true;
    },
    dropResponse(method, target, status) {
      if (method !== 'POST' || !lostHistory || target.pathname !== lostHistory.basePath + '/undo') return false;
      lostHistory.writes++;
      lostHistory.status = status;
      return replyLoss;
    },
  });
  await wait(async () => {
    if (server.exitCode !== null) throw Error('fixture server exited');
    return (await fetch(new URL('/health', origin)).catch(() => null))?.ok;
  }, 'fixture health');
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM_BIN || '/usr/bin/chromium',
    args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  evidence.chromium = browser.version();
  const context = await browser.newContext();
  const page = await context.newPage();
  const ws = [];
  const writes = [];
  let documents = 0;
  page.on('framenavigated', frame => { if (frame === page.mainFrame()) documents++; });
  page.on('websocket', socket => {
    const target = new URL(socket.url());
    if (target.pathname !== '/ws/progress') return;
    const entry = { project: Number(target.searchParams.get('project_id')), closed: false };
    ws.push(entry);
    socket.on('close', () => { entry.closed = true; });
  });
  page.on('request', req => {
    if (req.method() === 'POST') writes.push(new URL(req.url()).pathname);
  });
  page.on('response', response => {
    if (new URL(response.url()).pathname === '/health') {
      evidence.health.push({ stage, status: response.status(), fromWorker: response.fromServiceWorker() });
    }
  });

  stage = 'pending import and controlled page setup';
  await page.clock.install();
  await login(page);
  await workerReady(page);
  const project = await makeProject(page, context, 'S4 synthetic offline project');
  await page.getByTestId('tab-src').click();
  await panel(page).waitFor();
  await wait(() => sockets.has(project), 'server accepted normal progress WebSocket');
  await page.locator('input[type=file]').first().setInputFiles(join(media, mediaFile));
  const pending = await wait(async () => {
    const [source] = await sourceRows(context, project);
    return source?.status === 'pending' && source;
  }, 'actual server source is pending');
  await wait(() => access(transcodeEntered).then(() => true, () => false), 'real FFmpeg fixture reached its gate');
  await page.getByTestId('tab-cut').click();
  await wait(() => !sockets.has(project), 'fixture setup closed the first progress socket');
  await page.getByTestId('tab-src').click();
  await page.getByText('pending', { exact: false }).waitFor();
  await wait(() => sockets.has(project), 'already mounted source library subscribed');
  await panel(page).evaluate(node => { node.dataset.s4Mounted = 'before-outage'; });
  const originalDocuments = documents;
  const appSourceWrites = () => writes.filter(path => path === `${projects}/${project}/sources/upload`).length;
  assert.equal(appSourceWrites(), 1);

  stage = 'only progress transport interrupted until bounded retries end';
  const before = await page.evaluate(() => Date.now());
  await page.clock.pauseAt(before + 500);
  cutProgress = true;
  sockets.get(project).destroy();
  await wait(() => ws.at(-1)?.closed, 'browser saw original WebSocket close');
  const progress = evidence.progress = { project, source: pending.id, controller: await hasWorker(page),
    browserOnlineBefore: await page.evaluate(() => navigator.onLine), observedDelays: [], clockSlackMs: 0 };
  assert(progress.controller && progress.browserOnlineBefore);
  for (let i = 0; i < retryDelays.length; i++) {
    const delay = retryDelays[i];
    // DevTools 的 close 可早于页面 onclose。先让真实浏览器处理事件，再推进退避计时。
    await sleep(100);
    await page.clock.runFor(delay);
    progress.observedDelays.push(delay);
    if (i < retryDelays.length - 1) {
      let slack = 0;
      await wait(async () => {
        const count = eventsOf('transport drop', project).length;
        assert(count <= i + 1);
        if (count === i + 1) return ws.at(-1)?.closed;
        if (slack < delay * 2) {
          const step = Math.min(500, delay * 2 - slack);
          await page.clock.runFor(step);
          progress.clockSlackMs += step;
          slack += step;
        }
        return false;
      }, 'bounded failed attempt ' + (i + 1));
    }
  }
  assert.equal(eventsOf('transport drop', project).length, 9);
  progress.refusedRetries = eventsOf('transport drop', project).length;
  const attemptsAtExhaustion = ws.length;
  assert(evidence.health.some(row => row.stage === stage && row.status === 200));
  assert.equal(await page.getByText('网络已断开 · 只读模式', { exact: true }).count(), 0);

  stage = 'real source finishes while progress is still interrupted';
  await writeFile(delayRelease, '');
  const ready = await wait(async () => {
    const [source] = await sourceRows(context, project);
    return source?.status === 'ready' && source;
  }, 'authoritative synthetic transcode completes', 45000);
  assert.equal(ready.id, pending.id);
  progress.authoritativeReady = { id: ready.id, status: ready.status };
  cutProgress = false;
  await page.clock.runFor(35000);
  assert.equal(eventsOf('transport drop', project).length, 9);
  assert.equal(ws.length, attemptsAtExhaustion);
  assert.equal(sockets.has(project), false);
  assert.equal(await appendButton(page).count(), 0);
  assert.equal(await panel(page).getAttribute('data-s4-mounted'), 'before-outage');
  const retry = page.getByRole('button', { name: '恢复素材进度', exact: true });
  progress.beforeRecovery = { pending: await page.getByText('pending', { exact: false }).isVisible(),
    recoveryVisible: await retry.isVisible(), online: await page.evaluate(() => navigator.onLine),
    documentNavigations: documents - originalDocuments, uploadPosts: appSourceWrites() };
  assert(progress.beforeRecovery.pending && progress.beforeRecovery.online);
  assert(progress.beforeRecovery.recoveryVisible, 'healthy HTTP and ready server source, mounted UI remains pending without recovery action');
  stage = 'recover from the visible same-library action';
  await page.clock.resume();
  const listing = page.waitForResponse(response => new URL(response.url()).pathname === `${projects}/${project}/sources`
    && response.request().method() === 'GET' && response.ok());
  await retry.click();
  const restoredListing = await listing;
  const restoredRows = (await restoredListing.json()).sources;
  assert(restoredRows.some(row => row.id === ready.id && row.status === 'ready'));
  assert(restoredListing.fromServiceWorker());
  await appendButton(page).waitFor();
  await wait(() => sockets.has(project), 'explicit recovery reopened the authenticated WebSocket');
  assert.equal(await panel(page).getAttribute('data-s4-mounted'), 'before-outage');
  assert.equal(documents, originalDocuments);
  assert.equal(appSourceWrites(), 1);
  assert.equal((await sourceRows(context, project)).length, 1);
  await appendButton(page).click();
  const saved = await wait(async () => {
    const data = await projectClips(context, project);
    return data.clips.length === 1 && data.clips[0];
  }, 'user can add recovered source exactly once');
  assert.equal(saved.source_id, ready.id);
  assert.equal(writes.filter(path => path === `${projects}/${project}/clips`).length, 1);
  progress.recovery = { ready: true, currentMount: true, noNavigation: true, posts: { upload: 1, append: 1 },
    source: ready.id, clip: saved.id, fromWorker: restoredListing.fromServiceWorker() };

  stage = 'brief progress interruption recovers automatically';
  const successfulSockets = eventsOf('origin upgrade reply', project).filter(row => row.status === 101).length;
  sockets.get(project).destroy();
  await wait(() => eventsOf('origin upgrade reply', project).filter(row => row.status === 101).length === successfulSockets + 1
    && sockets.has(project), 'short interruption automatically reopened the progress stream');
  assert.equal(await retry.count(), 0);
  assert.equal(await panel(page).getAttribute('data-s4-mounted'), 'before-outage');
  evidence.shortProgress = { automatic: true, controller: await hasWorker(page) };

  stage = 'short real browser offline and persisted state';
  await page.getByTestId('tab-cut').click();
  const duration = page.getByLabel('定格秒数');
  await duration.fill('1.25');
  await context.setOffline(true);
  const banner = page.getByText('网络已断开 · 只读模式', { exact: true });
  await banner.waitFor();
  const split = page.getByRole('button', { name: '分割当前片段', exact: true });
  assert(await split.isDisabled());
  assert.equal(await duration.inputValue(), '1.25');
  const posts = writes.length;
  await context.setOffline(false);
  await banner.waitFor({ state: 'hidden' });
  assert.equal(await duration.inputValue(), '1.25');
  assert.equal(writes.length, posts);
  assert.deepEqual((await projectClips(context, project)).clips, [saved]);
  evidence.shortOffline = { controller: await hasWorker(page), readOnly: true,
    duration: await duration.inputValue(), persistedClip: saved.id, postsDuringRecovery: writes.length - posts };

  stage = 'leave the source library with a pending reconnect';
  await page.getByTestId('tab-src').click();
  await wait(() => sockets.has(project), 'source subscription restored on reentry');
  await page.clock.pauseAt(await page.evaluate(() => Date.now()) + 500);
  sockets.get(project).destroy();
  await wait(() => ws.at(-1)?.closed, 'browser saw the source socket close before leaving');
  const lifetimeCount = ws.length;
  await page.getByTestId('tab-cut').click();
  await page.clock.runFor(35000);
  assert.equal(ws.length, lifetimeCount);
  assert.equal(sockets.has(project), false);
  evidence.leaveAndSwitch = { noOldRetry: true, oldProject: project };
  await page.clock.resume();
  stage = 'changing projects isolates the mounted source library';
  await page.getByRole('button', { name: '← 项目', exact: true }).click();
  const otherProject = await makeProject(page, context, 'S4 synthetic second project');
  assert.notEqual(otherProject, project);
  await page.getByTestId('tab-src').click();
  await page.getByText('暂无素材', { exact: true }).waitFor();
  await wait(() => sockets.has(otherProject), 'new project has its own subscription');
  assert.equal(sockets.has(project), false);
  assert.equal(await panel(page).locator('..').getByText(mediaFile, { exact: true }).count(), 0);
  Object.assign(evidence.leaveAndSwitch, { otherProject, otherEmpty: true });
  await page.getByTestId('tab-cut').click();
  await proveHistory(context, page, otherProject, true);

  const unprotected = await browser.newContext({ serviceWorkers: 'block' });
  const unprotectedPage = await unprotected.newPage();
  await login(unprotectedPage);
  const unprotectedProject = await makeProject(unprotectedPage, unprotected, 'S4 synthetic history without worker');
  await proveHistory(unprotected, unprotectedPage, unprotectedProject, false);
  await unprotected.close();

  stage = 'ordinary unauthenticated denial';
  const guest = await browser.newContext();
  const guestPage = await guest.newPage();
  await guestPage.goto(origin.href);
  await guestPage.getByPlaceholder('用户名').waitFor();
  const denied = await guest.request.get(new URL(projects, origin).href);
  assert.equal(denied.status(), 401);
  const close = await guestPage.evaluate(id => new Promise(resolve => {
    const socket = new WebSocket(location.origin.replace(/^http/, 'ws') + '/ws/progress?project_id=' + id);
    socket.onclose = event => resolve(event.code);
  }), project);
  assert(eventsOf('origin upgrade reply', project).some(row => row.stage === stage && row.status === 401));
  assert.equal(close, 1006);
  evidence.auth = { http: denied.status(), progressHandshake: 401, browserClose: close };
  await guest.close();
} catch (error) {
  evidence.errors.push({ stage, message: error.message });
  console.error(stage, error.message);
  process.exitCode = 1;
} finally {
  if (browser) await browser.close();
  if (proxy) await new Promise(resolve => proxy.close(resolve));
  if (server?.exitCode === null) {
    await writeFile(delayRelease, '');
    const exited = new Promise(resolve => server.once('exit', resolve));
    server.kill();
    await exited;
  }
  await writeFile(join(out, 'offline.json'), JSON.stringify(evidence, null, 2) + '\n');
}
