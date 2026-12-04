import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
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
const mutations = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);
const upstreamWrites = [];
const now = () => Math.round(performance.now());
const proxyTrace = { workerResponses: [], webSocketUpgrades: 0 };
const sockets = new Map();
const delayRelease = join(out, 'release-transcode');
const transcodeEntered = join(out, 'transcode-started');
let stage = 'prepare';
let cutProgress = false;
let lostHistory = null;
let transformFault = null;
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

function observeWrites(page) {
  const writes = [];
  page.on('request', req => {
    if (!mutations.has(req.method())) return;
    const path = new URL(req.url()).pathname;
    writes.push({ method: req.method(), path, at: now(),
      ...(path.endsWith('/transform') ? { body: req.postDataJSON() } : {}) });
  });
  return writes;
}

function fixtureDatabase(project, clearHistory = false) {
  // 只操作此运行新建的合成 SQLite。保留已保存片段并建立无可撤销快照的检查点。
  return JSON.parse(execFileSync('python3', ['-c', `
import json, sqlite3, sys
db = sqlite3.connect(sys.argv[1], timeout=5)
pid = int(sys.argv[2])
if sys.argv[3] == 'true':
    with db:
        db.execute("DELETE FROM snaps WHERE project_id=?", (pid,))
version, epoch = db.execute("SELECT version, history_epoch FROM projects WHERE id=?", (pid,)).fetchone()
clips = db.execute("SELECT id,tx,ty,scale,rotation,fit_mode,flip_h,flip_v,freeze_duration_sec FROM clips WHERE project_id=? ORDER BY id", (pid,)).fetchall()
undo = db.execute("SELECT count(*) FROM snaps WHERE project_id=? AND stack='undo'", (pid,)).fetchone()[0]
redo = db.execute("SELECT count(*) FROM snaps WHERE project_id=? AND stack='redo'", (pid,)).fetchone()[0]
print(json.dumps(dict(version=version, epoch=epoch, clips=clips, undo=undo, redo=redo)))
`, join(out, 'data/app.db'), String(project), String(clearHistory)], { encoding: 'utf8' }));
}

async function proveShortOffline(context, page, project, withWorker, writes) {
  stage = withWorker ? 'short reconnect with Worker' : 'short reconnect with Worker disabled';
  assert.equal(await hasWorker(page), withWorker);
  const duration = page.getByLabel('定格秒数');
  const undo = page.getByRole('button', { name: '撤销', exact: true });
  const redo = page.getByRole('button', { name: '重做', exact: true });
  const split = page.getByRole('button', { name: '分割当前片段', exact: true });
  await wait(async () => !(await duration.isDisabled()) && await undo.isDisabled(), '已加载有片段且无撤销的检查点');
  await sleep(1200);
  const before = await projectClips(context, project);
  const dbBefore = fixtureDatabase(project);
  assert.equal(before.can_undo, false);
  assert(dbBefore.clips.length > 0 && dbBefore.undo === 0);
  const from = writes.length, proxyFrom = upstreamWrites.length;
  await duration.fill('1.25');
  await context.setOffline(true);
  const banner = page.getByText('网络已断开 · 只读模式', { exact: true });
  await banner.waitFor();
  assert(await split.isDisabled());
  assert.equal(await duration.inputValue(), '1.25');
  const reconnect = now();
  await context.setOffline(false);
  await banner.waitFor({ state: 'hidden' });
  const onlineSince = now();
  await sleep(2300);
  const waitedMs = now() - onlineSince;
  const after = await projectClips(context, project);
  const dbAfter = fixtureDatabase(project);
  const sample = {
    controller: await hasWorker(page), waitedMs, readOnly: true, duration: await duration.inputValue(),
    appWrites: writes.slice(from).map(({ at, ...row }) => ({ ...row, sinceReconnectMs: at - reconnect })),
    upstreamWrites: upstreamWrites.slice(proxyFrom).map(({ at, ...row }) => ({ ...row, sinceReconnectMs: at - reconnect })),
    undoEnabled: !(await undo.isDisabled()), redoEnabled: !(await redo.isDisabled()),
    serverBefore: { version: before.edit_version, undo: before.can_undo, redo: before.can_redo, clips: before.clips },
    serverAfter: { version: after.edit_version, undo: after.can_undo, redo: after.can_redo, clips: after.clips },
    dbBefore, dbAfter,
  };
  (evidence.shortOffline ??= {})[withWorker ? 'withWorker' : 'withoutWorker'] = sample;
  try {
    assert(waitedMs >= 2000);
    assert.equal(sample.duration, '1.25');
    assert.deepEqual(sample.serverAfter, sample.serverBefore);
    assert.deepEqual(dbAfter, dbBefore);
    assert.deepEqual({
      appWrites: sample.appWrites, upstreamWrites: sample.upstreamWrites,
      undo: sample.undoEnabled, redo: sample.redoEnabled,
    }, { appWrites: [], upstreamWrites: [], undo: before.can_undo, redo: before.can_redo });
  } catch {
    evidence.errors.push({ stage, message: 'unchanged input must preserve persisted contents, history controls and zero mutation traffic' });
    process.exitCode = 1;
  }
}

async function setOfflineThenOnline(context, page) {
  const banner = page.getByText('网络已断开 · 只读模式', { exact: true });
  await context.setOffline(true);
  await banner.waitFor();
  await context.setOffline(false);
  await banner.waitFor({ state: 'hidden' });
}

async function proveTransformEdits(context, page, project, writes) {
  stage = 'transform round trip without a persisted change';
  const original = fixtureDatabase(project);
  const clip = original.clips[0][0];
  const path = `${projects}/${project}/clips/${clip}/transform`;
  const patches = () => writes.filter(row => row.method === 'PATCH' && row.path === path);
  const forwarded = () => upstreamWrites.filter(row => row.method === 'PATCH' && row.path === path);
  const undo = page.getByRole('button', { name: '撤销', exact: true });
  const redo = page.getByRole('button', { name: '重做', exact: true });
  const error = page.getByText(/保存变换失败/);
  const x = page.getByRole('spinbutton', { name: 'X', exact: true });
  await page.getByTestId('tab-props').click();
  await x.waitFor();
  const edit = async value => {
    await x.fill(String(value));
    assert.equal(await x.inputValue(), String(value));
    await x.blur();
  };
  const base = { app: patches().length, upstream: forwarded().length };
  await x.fill('0.2');
  await edit(0);
  await sleep(2200);
  assert.deepEqual(fixtureDatabase(project), original);
  assert.equal(patches().length, base.app);
  assert.equal(forwarded().length, base.upstream);
  assert(await undo.isDisabled());
  evidence.transform = { roundTrip: { appPatches: 0, upstreamPatches: 0, version: original.version } };

  stage = 'online transform with a real history entry';
  await edit(0.25);
  await wait(() => fixtureDatabase(project).clips[0][1] === 0.25, '保存了真实变换');
  await wait(async () => !(await undo.isDisabled()), '真实变换回执启用撤销');
  assert.equal(fixtureDatabase(project).version, original.version + 1);
  assert.equal(patches().length - base.app, 1);
  assert.equal(forwarded().length - base.upstream, 1);
  await undo.click();
  await wait(async () => !(await redo.isDisabled()) && await x.inputValue() === '0', '撤销恢复真实持久化变换');
  assert.equal(fixtureDatabase(project).version, original.version + 2);
  assert.equal(patches().length - base.app, 1);
  evidence.transform.online = { saved: 0.25, undone: 0, appPatches: 1, upstreamPatches: 1,
    versions: [original.version, original.version + 1, original.version + 2] };

  async function trial(mode, value) {
    const previous = fixtureDatabase(project);
    const from = patches().length;
    const originFrom = forwarded().length;
    transformFault = { path, mode, rejections: 0 };
    await edit(value);
    await error.waitFor();
    const beforeRecovery = fixtureDatabase(project);
    const lostApplied = mode === 'partial body';
    assert.equal(beforeRecovery.version, previous.version + Number(lostApplied));
    assert.equal(beforeRecovery.clips[0][1], lostApplied ? value : previous.clips[0][1]);
    const rejected = transformFault.rejections;
    transformFault = null;
    await setOfflineThenOnline(context, page);
    await wait(() => fixtureDatabase(project).clips[0][1] === value, '数据库确认变换已保存');
    await sleep(2200);
    const after = fixtureDatabase(project);
    assert.equal(after.version, previous.version + 1);
    assert.equal((await projectClips(context, project)).edit_version, String(after.version));
    assert.equal(await x.inputValue(), String(value));
    assert(!(await undo.isDisabled()));
    assert(await redo.isDisabled());
    assert.equal(patches().length - from, lostApplied ? 1 : 2);
    assert.equal(forwarded().length - originFrom, 1);
    assert.equal(rejected, lostApplied ? 0 : 1);
    return { value, versions: [previous.version, beforeRecovery.version, after.version], proxyRejected: rejected,
      appPatches: patches().slice(from), upstreamPatches: forwarded().slice(originFrom) };
  }
  stage = 'in-flight transform committed with a lost response';
  evidence.transform.lostReceipt = await trial('partial body', 0.4);
  stage = 'in-flight transform rejected before reaching the origin';
  await error.waitFor({ state: 'hidden' });
  evidence.transform.notApplied = await trial('reject', 0.55);

  stage = 'leave project with an unresolved failed transform';
  await error.waitFor({ state: 'hidden' });
  const oldCheckpoint = fixtureDatabase(project);
  transformFault = { path, mode: 'reject', rejections: 0 };
  await edit(0.75);
  await error.waitFor();
  assert.equal(transformFault.rejections, 1);
  transformFault = null;
  const onLeave = { checkpoint: oldCheckpoint, patchCount: patches().length, upstreamCount: forwarded().length, path };
  await page.getByTestId('tab-cut').click();
  return onLeave;
}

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
      if (method === 'PATCH' && transformFault?.mode === 'reject' && target.pathname === transformFault.path) {
        transformFault.rejections++;
        return 503;
      }
      if (method !== 'GET' || !lostHistory || lostHistory.allowReceipt ||
        target.pathname !== lostHistory.basePath + '/clips' || !target.searchParams.has('operation_id')) return false;
      lostHistory.readDrops++;
      return true;
    },
    dropResponse(method, target, status) {
      if (mutations.has(method)) upstreamWrites.push({ method, path: target.pathname, status, at: now() });
      if (method === 'PATCH' && transformFault?.mode === 'partial body' && target.pathname === transformFault.path) return transformFault.mode;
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
  const writes = observeWrites(page);
  let documents = 0;
  page.on('framenavigated', frame => { if (frame === page.mainFrame()) documents++; });
  page.on('websocket', socket => {
    const target = new URL(socket.url());
    if (target.pathname !== '/ws/progress') return;
    const entry = { project: Number(target.searchParams.get('project_id')), closed: false };
    ws.push(entry);
    socket.on('close', () => { entry.closed = true; });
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
  const appSourceWrites = () => writes.filter(row => row.method === 'POST' && row.path === `${projects}/${project}/sources/upload`).length;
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
  assert.equal(writes.filter(row => row.method === 'POST' && row.path === `${projects}/${project}/clips`).length, 1);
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

  stage = 'prepare saved clip with empty fixture history';
  await page.getByRole('button', { name: '← 项目', exact: true }).click();
  await page.getByPlaceholder('新项目名').waitFor();
  fixtureDatabase(project, true);
  await page.getByText('S4 synthetic offline project', { exact: true }).click();
  await proveShortOffline(context, page, project, true, writes);
  const oldProjectTransform = process.env.S4_QUIET_ONLY === '1' ? null : await proveTransformEdits(context, page, project, writes);

  stage = 'leave the source library with a pending reconnect';
  await page.getByTestId('tab-src').click();
  await wait(() => sockets.has(project), 'source subscription restored on reentry');
  await wait(() => ws.at(-1)?.project === project && !ws.at(-1).closed, 'browser recorded the current progress socket');
  await page.clock.pauseAt(await page.evaluate(() => Date.now()) + 500);
  sockets.get(project).destroy();
  await wait(() => ws.at(-1)?.closed, 'browser saw the source socket close before leaving');
  const lifetimeCount = ws.length;
  await page.getByTestId('tab-cut').click();
  await panel(page).waitFor({ state: 'hidden' });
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
  if (oldProjectTransform) {
    await sleep(2200);
    const { checkpoint, patchCount, path, upstreamCount } = oldProjectTransform;
    assert.deepEqual(fixtureDatabase(project), checkpoint);
    assert.equal(writes.filter(row => row.method === 'PATCH' && row.path === path).length, patchCount);
    assert.equal(upstreamWrites.filter(row => row.method === 'PATCH' && row.path === path).length, upstreamCount);
    assert.equal(fixtureDatabase(otherProject).clips.length, 0);
    evidence.transform.projectSwitch = { oldProject: project, newProject: otherProject, unchangedVersion: checkpoint.version,
      oldProjectAppPatchesAfterLeaving: 0, oldProjectUpstreamPatchesAfterLeaving: 0 };
  }
  await page.getByTestId('tab-cut').click();
  await proveHistory(context, page, otherProject, true);

  const unprotected = await browser.newContext({ serviceWorkers: 'block' });
  const unprotectedPage = await unprotected.newPage();
  const unprotectedWrites = observeWrites(unprotectedPage);
  await login(unprotectedPage);
  fixtureDatabase(project, true);
  await unprotectedPage.getByText('S4 synthetic offline project', { exact: true }).click();
  await proveShortOffline(unprotected, unprotectedPage, project, false, unprotectedWrites);
  await unprotectedPage.getByRole('button', { name: '← 项目', exact: true }).click();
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
