import { chromium } from "playwright";
import { createHash } from "node:crypto";
import { spawn, spawnSync } from "node:child_process";
import { createServer as createNetServer } from "node:net";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const CHROMIUM_PATH = process.env.V539_CHROMIUM_PATH
  ?? "D:\\Users\\{user}\\AppData\\Local\\ms-playwright\\chromium-1228\\chrome-win64\\chrome.exe";
const externalAppUrl = process.env.V539_APP_URL;
const managedServer = process.env.V539_MANAGED_SERVER !== "0" && !externalAppUrl;
let appUrl = externalAppUrl ?? "";
let serverProcess = null;
let serverTempRoot = null;
const __dirname = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(__dirname, "..", "..");
const distRoot = join(repoRoot, "web", "dist");
const outputDir = join(repoRoot, "docs", "test-results-browser-v539");
const reportPath = join(outputDir, "report-v539.json");
const viewports = [
  { name: "mobile-384-dpr1", width: 384, height: 792, dpr: 1 },
  { name: "mobile-375-dpr3", width: 375, height: 812, dpr: 3 },
  { name: "desktop-phone-1024", width: 1024, height: 768, dpr: 1 },
];
const tabs = ["cut", "move", "props", "ai", "src", "export"];
const controlSelector = [
  "button",
  "select",
  "input:not([type='hidden']):not([type='file'])",
  "[role='button']",
  "[role='tab']",
].join(",");
const UI = {
  userPlaceholder: "\u7528\u6237\u540d",
  passwordPlaceholder: "\u5bc6\u7801",
  loginButton: "\u767b\u5f55",
  projects: "\u9879\u76ee",
  newProject: "\u65b0\u5efa",
  backToProjects: "\u2190 \u9879\u76ee",
  sourceLibrary: "\u7d20\u6750\u5e93",
  uploadFiles: "\u4e0a\u4f20\u6587\u4ef6",
  selectAllVideos: "\u5168\u9009\u89c6\u9891",
  storageManagement: "\u5b58\u50a8\u7ba1\u7406",
};
const fallbackTextByTab = {
  src: [
    "\u52a0\u8f7d\u7d20\u6750\u6d4f\u89c8...",
    "\u52a0\u8f7d\u7d20\u6750\u5e93...",
  ],
  export: ["\u52a0\u8f7d\u5bfc\u51fa\u9762\u677f..."],
};
const sideEffectPath = /\/(?:api\/(?:media-roots|browse|probe-file|exports|storage\/details|projects\/\d+\/sources)|ws\/progress)(?:[/?]|$)/;

mkdirSync(outputDir, { recursive: true });

const sleep = (ms) => new Promise((resolvePromise) => setTimeout(resolvePromise, ms));

async function reservePort() {
  const listener = createNetServer();
  await new Promise((resolvePromise, reject) => {
    listener.once("error", reject);
    listener.listen(0, "127.0.0.1", resolvePromise);
  });
  const address = listener.address();
  if (!address || typeof address === "string") {
    listener.close();
    throw new Error("无法取得临时服务端口");
  }
  const port = address.port;
  await new Promise((resolvePromise, reject) => listener.close((error) => error ? reject(error) : resolvePromise()));
  return port;
}

function prepareServerConfig(port) {
  serverTempRoot = mkdtempSync(join(tmpdir(), "new-docket-cut-v539-"));
  const dataDir = join(serverTempRoot, "data").replaceAll("\\", "/");
  const source = readFileSync(join(repoRoot, "config.yaml"), "utf8");
  const withAddress = source.replace(/addr:\s*"[^"]+"/, `addr: "127.0.0.1:${port}"`);
  const config = withAddress.replace(/data_dir:\s*"[^"]+"/, `data_dir: "${dataDir}"`);
  if (config === source || !config.includes(`127.0.0.1:${port}`) || !config.includes(dataDir)) {
    throw new Error("无法生成受控浏览器验收配置");
  }
  const configPath = join(serverTempRoot, "config.yaml");
  writeFileSync(configPath, config, "utf8");
  return { configPath, dataDir };
}

async function waitForHealth(url, logs) {
  // 首次构建可能需要编译全部后端依赖，允许编译冷启动完成。
  const deadline = Date.now() + 120000;
  let lastError = "未收到健康检查响应";
  while (Date.now() < deadline) {
    if (serverProcess?.exitCode != null) {
      throw new Error(`受控服务提前退出: ${logs.join("\\n")}`);
    }
    try {
      const response = await fetch(`${url}/health`);
      if (response.ok) return;
      lastError = `HTTP ${response.status}`;
    } catch (error) {
      lastError = error instanceof Error ? error.message : String(error);
    }
    await sleep(250);
  }
  throw new Error(`受控服务健康检查超时: ${lastError}\\n${logs.join("\\n")}`);
}

async function startManagedServer() {
  if (!existsSync(join(distRoot, "index.html"))) {
    throw new Error("缺少 web/dist/index.html，请先执行 npm run build");
  }
  const port = await reservePort();
  const { configPath, dataDir } = prepareServerConfig(port);
  const logs = [];
  const goCommand = process.platform === "win32" ? "go.exe" : "go";
  const serverExecutable = join(
    serverTempRoot,
    process.platform === "win32" ? "new-docket-cut-v539-server.exe" : "new-docket-cut-v539-server",
  );
  const goCacheRoot = join(repoRoot, "web", "node_modules", ".cache", "go-build-v539");
  const goTempRoot = join(serverTempRoot, "go-tmp");
  mkdirSync(goCacheRoot, { recursive: true });
  mkdirSync(goTempRoot, { recursive: true });
  const buildEnv = {
    ...process.env,
    GOCACHE: goCacheRoot,
    GOTMPDIR: goTempRoot,
  };
  const build = spawnSync(goCommand, ["build", "-o", serverExecutable, "./cmd/server"], {
    cwd: repoRoot,
    env: buildEnv,
    encoding: "utf8",
  });
  if (build.error || build.status !== 0) {
    const detail = [build.error?.message, build.stderr, build.stdout]
      .filter(Boolean)
      .join("\n")
      .trim();
    throw new Error(`受控服务构建失败${detail ? `: ${detail}` : ""}`);
  }
  const spawnOptions = process.platform === "win32"
    ? {
      cwd: repoRoot,
      env: { ...process.env, CONFIG: configPath },
      windowsHide: true,
      stdio: "ignore",
    }
    : {
      cwd: repoRoot,
      env: { ...process.env, CONFIG: configPath },
      stdio: ["ignore", "pipe", "pipe"],
  };
  serverProcess = spawn(serverExecutable, [], spawnOptions);
  const capture = (chunk) => {
    const text = String(chunk).trim();
    if (text) logs.push(text.slice(-2000));
  };
  serverProcess.stdout?.on("data", capture);
  serverProcess.stderr?.on("data", capture);
  serverProcess.on("error", (error) => capture(`process error: ${error.message}`));
  appUrl = `http://127.0.0.1:${port}`;
  await waitForHealth(appUrl, logs);
  return { managed: true, command: "go build ./cmd/server -> temporary server binary", port, dataDir };
}

async function waitForManagedProcessExit(child) {
  const exitDeadline = Date.now() + 30000;
  if (process.platform === "win32") {
    while (Date.now() < exitDeadline) {
      const probe = spawnSync("tasklist", ["/FI", `PID eq ${child.pid}`, "/NH"], {
        encoding: "utf8",
        stdio: ["ignore", "pipe", "ignore"],
      });
      const output = `${probe.stdout ?? ""}`;
      if (probe.error || probe.status !== 0 || !new RegExp(`\\b${child.pid}\\b`).test(output)) return;
      await sleep(100);
    }
    throw new Error("受控服务进程未在清理期限内退出");
  }
  if (child.exitCode != null) return;
  const exited = await Promise.race([
    new Promise((resolvePromise) => child.once("exit", () => resolvePromise(true))),
    sleep(30000).then(() => false),
  ]);
  if (!exited && child.exitCode == null) {
    throw new Error("受控服务进程未在清理期限内退出");
  }
}

async function stopManagedServer() {
  const processToStop = serverProcess;
  let processError = null;
  try {
    if (processToStop && processToStop.exitCode == null) {
      if (process.platform === "win32" && processToStop.pid) {
        spawnSync("taskkill", ["/PID", String(processToStop.pid), "/T", "/F"], { stdio: "ignore" });
      } else {
        processToStop.kill("SIGTERM");
      }
      processToStop.stdout?.destroy();
      processToStop.stderr?.destroy();
      await waitForManagedProcessExit(processToStop);
    }
  } catch (error) {
    processError = error;
  } finally {
    serverProcess = null;
  }
  let cleanupError = null;
  try {
    await removeManagedTempRoot();
  } catch (error) {
    cleanupError = error;
  }
  if (processError || cleanupError) {
    const details = [processError, cleanupError]
      .filter(Boolean)
      .map((error) => error instanceof Error ? error.message : String(error))
      .join("; ");
    throw new Error(`受控服务清理失败: ${details}`);
  }
}

async function removeManagedTempRoot() {
  if (!serverTempRoot) return;
  const target = serverTempRoot;
  const cleanupDeadline = Date.now() + 30000;
  let lastError = null;
  // Windows 进程退出事件与文件句柄释放可能存在短暂竞态；只在实际删除失败时重试。
  while (Date.now() < cleanupDeadline) {
    try {
      rmSync(target, { recursive: true, force: true });
      serverTempRoot = null;
      return;
    } catch (error) {
      lastError = error;
      if (process.platform === "win32" && existsSync(target)) {
        const fallback = spawnSync(
          process.env.ComSpec ?? "cmd.exe",
          ["/d", "/s", "/c", 'rmdir /s /q "%V539_CLEANUP_TARGET%"'],
          {
            env: { ...process.env, V539_CLEANUP_TARGET: target },
            stdio: "ignore",
          },
        );
        if (!fallback.error && !existsSync(target)) {
          serverTempRoot = null;
          return;
        }
      }
      if (!existsSync(target)) {
        serverTempRoot = null;
        return;
      }
      await sleep(100);
    }
  }
  throw lastError ?? new Error(`清理受控服务临时目录超时: ${target}`);
}

async function login(page) {
  await page.goto(appUrl, { waitUntil: "networkidle" });
  const user = page.locator(`input[placeholder="${UI.userPlaceholder}"]`);
  if (await user.count()) {
    await user.fill("admin");
    await page.locator(`input[placeholder="${UI.passwordPlaceholder}"]`).fill("admin");
    await page.getByRole("button", { name: UI.loginButton, exact: true }).click();
    await page.getByText(UI.projects, { exact: true }).waitFor();
  }
}

async function createProject(page, name) {
  return page.evaluate(async (projectName) => {
    const response = await fetch("/api/projects", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: projectName }),
    });
    if (!response.ok) throw new Error(`create project HTTP ${response.status}`);
    return response.json();
  }, name);
}

async function deleteProject(page, projectId) {
  return page.evaluate(async (id) => {
    const response = await fetch(`/api/projects/${id}`, {
      method: "DELETE",
      credentials: "include",
    });
    return { ok: response.ok, status: response.status };
  }, projectId);
}

async function waitForTabReady(page, tab) {
  await page.waitForFunction((key) => (
    document.querySelector(`[data-testid="tab-${key}"]`)?.getAttribute("aria-selected") === "true"
  ), tab, { timeout: 15000 });
  const fallbackTexts = fallbackTextByTab[tab] ?? [];
  if (fallbackTexts.length > 0) {
    await page.waitForFunction((texts) => {
      const bodyText = document.body.innerText;
      return texts.every((text) => !bodyText.includes(text));
    }, fallbackTexts, { timeout: 15000 });
  }
  if (tab === "src") {
    await page.getByText(UI.sourceLibrary, { exact: true }).waitFor({ timeout: 15000 });
    await page.getByRole("button", { name: UI.uploadFiles, exact: true }).waitFor({ timeout: 15000 });
    // 骨架文案消失不代表文件列表已完成请求；等待列表操作控件证明素材数据已就绪。
    await page.getByRole("button", { name: UI.selectAllVideos, exact: true }).waitFor({ timeout: 15000 });
  } else if (tab === "export") {
    await page.getByText(UI.storageManagement, { exact: true }).waitFor({ timeout: 15000 });
  }
  await page.evaluate(() => window.scrollTo(0, 0));
}

async function selectTab(page, tab) {
  await page.getByTestId(`tab-${tab}`).click();
  await waitForTabReady(page, tab);
}

async function waitForNetworkSettled(page) {
  // 以浏览器网络状态作为条件，避免用固定 sleep 猜测 React 副作用完成时间。
  await page.waitForLoadState("networkidle", { timeout: 5000 }).catch(() => {});
}

function createNetworkTracker(page) {
  let phase = "boot";
  const requests = [];
  const websockets = [];
  page.on("request", (request) => {
    requests.push({ phase, method: request.method(), url: request.url() });
  });
  page.on("websocket", (websocket) => {
    const record = { phase, url: websocket.url(), openedAt: new Date().toISOString(), closedAt: null };
    websockets.push(record);
    websocket.on("close", () => { record.closedAt = new Date().toISOString(); });
  });
  return {
    setPhase(nextPhase) { phase = nextPhase; },
    reset() { requests.length = 0; websockets.length = 0; },
    snapshot() {
      return {
        requests: requests.filter((item) => sideEffectPath.test(new URL(item.url).pathname)),
        websockets: websockets.map((item) => ({ ...item })),
      };
    },
    activeWebSockets() {
      return websockets.filter((item) => item.closedAt == null && sideEffectPath.test(new URL(item.url).pathname));
    },
  };
}

async function verifyNetworkLifecycle(page) {
  const tracker = createNetworkTracker(page);
  await selectTab(page, "cut");

  tracker.reset();
  tracker.setPhase("default-cut");
  await selectTab(page, "cut");
  await waitForNetworkSettled(page);
  const defaultCut = tracker.snapshot();
  if (defaultCut.requests.length > 0 || defaultCut.websockets.length > 0) {
    throw new Error(`默认剪辑 Tab 产生素材/导出副作用: ${JSON.stringify(defaultCut)}`);
  }

  tracker.reset();
  tracker.setPhase("src");
  await selectTab(page, "src");
  await waitForNetworkSettled(page);
  const src = tracker.snapshot();
  if (src.requests.length === 0 && src.websockets.length === 0) {
    throw new Error("素材 Tab 未产生可观测的素材请求或 WebSocket");
  }

  tracker.setPhase("after-src");
  await selectTab(page, "cut");
  const deadline = Date.now() + 5000;
  while (tracker.activeWebSockets().length > 0 && Date.now() < deadline) await sleep(100);
  const afterLeavingSrc = tracker.snapshot();
  if (tracker.activeWebSockets().length > 0) {
    throw new Error(`离开素材 Tab 后仍有活跃 WebSocket: ${JSON.stringify(afterLeavingSrc)}`);
  }

  return { defaultCut, src, afterLeavingSrc };
}

async function measureVisibleControls(page) {
  return page.evaluate((selector) => {
    const visible = (element) => {
      const style = getComputedStyle(element);
      const rect = element.getBoundingClientRect();
      return style.display !== "none"
        && style.visibility !== "hidden"
        && Number(style.opacity) !== 0
        && rect.width > 0
        && rect.height > 0;
    };
    const label = (element) => {
      const text = (element.getAttribute("aria-label")
        || element.getAttribute("title")
        || element.textContent
        || element.getAttribute("placeholder")
        || element.tagName).trim();
      return text.replace(/\s+/g, " ").slice(0, 100);
    };
    const controls = [...document.querySelectorAll(`.phone ${selector}`)]
      .filter(visible)
      .map((element) => {
        const rect = element.getBoundingClientRect();
        return {
          tag: element.tagName.toLowerCase(),
          text: label(element),
          width: Number(rect.width.toFixed(2)),
          height: Number(rect.height.toFixed(2)),
          left: Number(rect.left.toFixed(2)),
          top: Number(rect.top.toFixed(2)),
        };
      });
    const phone = document.querySelector(".phone");
    const phoneRect = phone?.getBoundingClientRect();
    const overflowing = phone && phoneRect
      ? [...phone.querySelectorAll("*")]
        .filter(visible)
        .map((element) => {
          const rect = element.getBoundingClientRect();
          return {
            tag: element.tagName.toLowerCase(),
            text: label(element),
            left: Number(rect.left.toFixed(2)),
            right: Number(rect.right.toFixed(2)),
            width: Number(rect.width.toFixed(2)),
          };
        })
        .filter((item) => item.left < phoneRect.left - 0.5 || item.right > phoneRect.right + 0.5)
        .slice(0, 20)
      : [];
    return {
      total: controls.length,
      failed: controls.filter((item) => item.width < 44 || item.height < 44),
      controls,
      pageOverflow: document.documentElement.scrollWidth - window.innerWidth,
      phoneOverflow: phone ? phone.scrollWidth - phone.clientWidth : null,
      overflowing,
    };
  }, controlSelector);
}

async function measureProjectLayout(page) {
  return page.evaluate((newProjectText) => {
    const button = [...document.querySelectorAll("button")]
      .find((element) => element.textContent?.trim() === newProjectText);
    if (!button) throw new Error("找不到新建按钮");
    const range = document.createRange();
    range.selectNodeContents(button);
    const rect = button.getBoundingClientRect();
    const phone = document.querySelector(".phone");
    return {
      newButton: {
        width: Number(rect.width.toFixed(2)),
        height: Number(rect.height.toFixed(2)),
        textLines: range.getClientRects().length,
        whiteSpace: getComputedStyle(button).whiteSpace,
      },
      pageOverflow: document.documentElement.scrollWidth - window.innerWidth,
      phoneOverflow: phone ? phone.scrollWidth - phone.clientWidth : null,
    };
  }, UI.newProject);
}

async function measureTabs(page) {
  return page.evaluate(() => {
    const items = [...document.querySelectorAll('[role="tab"]')].map((element) => {
      const rect = element.getBoundingClientRect();
      return {
        text: element.textContent?.trim() ?? "",
        top: Number(rect.top.toFixed(2)),
        width: Number(rect.width.toFixed(2)),
        height: Number(rect.height.toFixed(2)),
        truncated: element.scrollWidth > element.clientWidth,
      };
    });
    const rows = new Set(items.map((item) => Math.round(item.top))).size;
    return { total: items.length, rows, items };
  });
}

async function assetEvidence(page) {
  return page.evaluate(() => ({
    scripts: [...document.scripts].map((item) => item.src).filter(Boolean),
    styles: [...document.querySelectorAll('link[rel="stylesheet"]')].map((item) => item.href),
  }));
}

function sha256(value) {
  return createHash("sha256").update(value).digest("hex");
}

async function verifyCurrentAssets(evidence) {
  const urls = [...evidence.scripts, ...evidence.styles];
  if (urls.length === 0) throw new Error("页面没有加载 JS/CSS 构建资产");
  const distBase = resolve(distRoot);
  const checks = [];
  for (const assetUrl of urls) {
    const parsed = new URL(assetUrl);
    const localPath = resolve(distRoot, `.${parsed.pathname}`);
    const rel = relative(distBase, localPath);
    if (!rel || rel.startsWith("..") || resolve(distBase, rel) !== localPath || !existsSync(localPath)) {
      throw new Error(`构建资产不在当前 dist 内: ${assetUrl}`);
    }
    const local = readFileSync(localPath);
    const response = await fetch(assetUrl);
    if (!response.ok) throw new Error(`构建资产 HTTP ${response.status}: ${assetUrl}`);
    const remote = Buffer.from(await response.arrayBuffer());
    const localHash = sha256(local);
    const remoteHash = sha256(remote);
    if (localHash !== remoteHash) throw new Error(`构建资产哈希不一致: ${assetUrl}`);
    checks.push({ url: assetUrl, file: rel.replaceAll("\\", "/"), sha256: localHash, bytes: local.byteLength });
  }
  return { checks };
}

async function main() {
  let serverInfo = { managed: false, external: Boolean(externalAppUrl) };
  let browser = null;
  const report = {
    appUrl: null,
    server: null,
    browserVersion: null,
    startedAt: new Date().toISOString(),
    projectId: null,
    projectName: `v539-touch-${Date.now()}`,
    assets: null,
    network: null,
    viewports: [],
    cleanup: null,
  };
  let failed = false;

  try {
    if (managedServer) serverInfo = await startManagedServer();
    if (!appUrl) throw new Error("未配置 V539_APP_URL，且受控服务未启动");
    report.appUrl = appUrl;
    report.server = serverInfo;
    browser = await chromium.launch({
      headless: true,
      executablePath: CHROMIUM_PATH,
      args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-gpu"],
    });
    report.browserVersion = browser.version();

    const setupContext = await browser.newContext({ viewport: { width: 384, height: 792 }, deviceScaleFactor: 1 });
    const setupPage = await setupContext.newPage();
    await login(setupPage);
    const evidence = await assetEvidence(setupPage);
    report.assets = await verifyCurrentAssets(evidence);
    const projectLayout = await measureProjectLayout(setupPage);
    await setupPage.screenshot({ path: join(outputDir, "projects-mobile-384-dpr1.png"), fullPage: true });
    const created = await createProject(setupPage, report.projectName);
    report.projectId = created.id;
    report.projectLayout = projectLayout;
    failed ||= projectLayout.newButton.textLines !== 1
      || projectLayout.newButton.width < 44
      || projectLayout.newButton.height < 44
      || projectLayout.pageOverflow > 0
      || (projectLayout.phoneOverflow ?? 0) > 0;
    await setupContext.close();

    for (const viewport of viewports) {
      const context = await browser.newContext({ viewport: { width: viewport.width, height: viewport.height }, deviceScaleFactor: viewport.dpr });
      const page = await context.newPage();
      await login(page);
      await page.getByText(report.projectName, { exact: true }).click();
      await waitForTabReady(page, "cut");
      if (report.network == null) {
        report.network = await verifyNetworkLifecycle(page);
      }
      const viewportResult = { ...viewport, tabsLayout: await measureTabs(page), tabs: [] };
      failed ||= viewportResult.tabsLayout.total !== 6
        || viewportResult.tabsLayout.rows !== 1
        || viewportResult.tabsLayout.items.some((item) => item.truncated);
      for (const tab of tabs) {
        await selectTab(page, tab);
        const measurement = await measureVisibleControls(page);
        viewportResult.tabs.push({ tab, ...measurement });
        console.log(`[${viewport.name}/${tab}] controls=${measurement.total} failed=${measurement.failed.length} pageOverflow=${measurement.pageOverflow}px phoneOverflow=${measurement.phoneOverflow}px`);
        failed ||= measurement.failed.length > 0 || measurement.pageOverflow > 0 || (measurement.phoneOverflow ?? 0) > 0;
        await page.screenshot({ path: join(outputDir, `${viewport.name}-${tab}.png`), fullPage: true });
      }
      report.viewports.push(viewportResult);
      await page.getByRole("button", { name: UI.backToProjects, exact: true }).click();
      await page.waitForFunction(() => document.querySelector(".phone") == null, null, { timeout: 10000 }).catch(() => {});
      await context.close();
    }
  } catch (error) {
    failed = true;
    report.error = error instanceof Error ? `${error.name}: ${error.message}` : String(error);
    console.error(report.error);
  } finally {
    if (browser && report.projectId != null) {
      let cleanupContext = null;
      try {
        cleanupContext = await browser.newContext();
        const cleanupPage = await cleanupContext.newPage();
        await login(cleanupPage);
        report.cleanup = await deleteProject(cleanupPage, report.projectId);
        failed ||= !report.cleanup.ok;
      } catch (error) {
        failed = true;
        report.cleanup = { ok: false, error: String(error) };
      } finally {
        if (cleanupContext) {
          try {
            await cleanupContext.close();
          } catch (error) {
            failed = true;
            report.cleanupContext = { ok: false, error: String(error) };
          }
        }
      }
    }
    if (browser) {
      try {
        await browser.close();
        report.browserCleanup = { ok: true };
      } catch (error) {
        failed = true;
        report.browserCleanup = { ok: false, error: String(error) };
      }
    }
    if (managedServer) {
      try {
        await stopManagedServer();
        report.serverCleanup = { ok: true };
      } catch (error) {
        failed = true;
        report.serverCleanup = { ok: false, error: String(error) };
      }
    }
    report.finishedAt = new Date().toISOString();
    report.status = failed ? "FAIL" : "PASS";
    try {
      writeFileSync(reportPath, `${JSON.stringify(report, null, 2)}\n`, "utf8");
    } catch (error) {
      failed = true;
      console.error(`浏览器验收报告写入失败: ${error instanceof Error ? error.message : String(error)}`);
    }
  }

  console.log(`[v5.39] ${report.status}, report: ${reportPath}`);
  if (failed) process.exitCode = 1;
}

await main();
