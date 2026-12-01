import assert from "node:assert/strict";
import { createServer, request } from "node:http";
import { connect } from "node:net";
import { setTimeout as delay } from "node:timers/promises";
import { chromium } from "playwright";

const upstream = new URL(process.argv[2]);
const password = process.argv[3];
const projectName = "RC1 安装试剪";
let throttledSamples = 0;

// Limit only the real NAS speed sample over HTTP. Browser connection
// properties and media requests go through the normal browser path.
const proxy = createServer((req, res) => {
  const path = req.url;
  const forwarded = request(new URL(path, upstream), { method: req.method, headers: req.headers }, async (incoming) => {
    res.writeHead(incoming.statusCode, incoming.headers);
    if (path !== "/api/preview-network-sample" || incoming.statusCode !== 200) {
      incoming.pipe(res);
      return;
    }
    throttledSamples++;
    res.flushHeaders();
    try {
      for await (const buffer of incoming) {
        for (let offset = 0; offset < buffer.length && !res.destroyed; offset += 16 * 1024) {
          await delay(55);
          if (res.destroyed) return;
          res.write(buffer.subarray(offset, offset + 16 * 1024));
        }
      }
      res.end();
    } catch {
      res.destroy();
    }
  });
  forwarded.on("error", () => { if (!res.headersSent) res.writeHead(502); res.end(); });
  req.on("aborted", () => forwarded.destroy());
  res.on("close", () => forwarded.destroy());
  req.pipe(forwarded);
});
proxy.on("upgrade", (req, socket, head) => {
  const remote = connect(Number(upstream.port), upstream.hostname, () => {
    const headers = Object.entries(req.headers).map(([name, value]) => `${name}: ${value}\r\n`).join("");
    remote.write(`${req.method} ${req.url} HTTP/${req.httpVersion}\r\n${headers}\r\n`);
    if (head.length > 0) remote.write(head);
    socket.pipe(remote).pipe(socket);
  });
  remote.on("error", () => socket.destroy());
  socket.on("error", () => remote.destroy());
  socket.on("close", () => remote.destroy());
});
await new Promise((resolve, reject) => proxy.once("error", reject).listen(0, "127.0.0.1", resolve));
const origin = `http://rc1-nas.test:${proxy.address().port}`;

async function eventually(read, agrees, message, timeout = 20_000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    const result = await read();
    if (agrees(result)) return result;
    await delay(150);
  }
  assert.fail(message);
}

async function signedIn(browser, width) {
  const context = await browser.newContext({
    viewport: { width, height: 800 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2,
  });
  const page = await context.newPage();
  page.setDefaultTimeout(15_000);
  await page.goto(origin);
  assert.equal(await page.evaluate(() => globalThis.isSecureContext), false);
  await page.getByText("当前不是安全连接，添加到桌面和断网页面不可用").waitFor();
  await page.getByPlaceholder("用户名").fill("admin");
  await page.getByPlaceholder("密码", { exact: true }).fill(password);
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.getByPlaceholder("新项目名").waitFor();
  return page;
}

async function openEditor(page) {
  await page.getByText(projectName, { exact: true }).click();
  await page.getByRole("heading", { name: "编辑器" }).waitFor();
  const fits = await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
  assert.equal(fits, true, "竖屏页面不应横向溢出");
}

async function readJSON(page, path) {
  const reply = await page.evaluate(async (url) => {
    const response = await fetch(url, { cache: "no-store" });
    return { status: response.status, body: await response.json() };
  }, path);
  assert.equal(reply.status, 200, path);
  return reply.body;
}

let browser;
try {
  browser = await chromium.launch({
    executablePath: process.env.CHROMIUM_PATH || undefined,
    args: ["--host-resolver-rules=MAP rc1-nas.test 127.0.0.1", "--no-proxy-server"],
  });
  const primary = await signedIn(browser, 360);
  await primary.getByPlaceholder("新项目名").fill(projectName);
  await primary.getByRole("button", { name: "新建", exact: true }).click();
  await openEditor(primary);
  const { id } = (await readJSON(primary, "/api/projects")).projects.find(project => project.name === projectName);
  const base = `/api/projects/${id}`;
  const clipCount = (page, count) =>
    eventually(() => readJSON(page, base + "/clips"), value => value.clips.length === count, `片段数未达到 ${count}`);

  await primary.getByTestId("tab-src").click();
  await primary.getByText("rc1-source.mp4", { exact: true }).waitFor();
  await primary.getByRole("button", { name: "导入本目录全部视频" }).click();
  await primary.getByRole("button", { name: "追加到末尾" }).click();
  await clipCount(primary, 1);
  await primary.getByTestId("tab-cut").click();
  const progress = primary.getByRole("slider", { name: "进度" });
  await progress.waitFor();
  const bounds = await progress.boundingBox();
  assert.ok(bounds, "已导入素材有可用预览进度条");
  await primary.mouse.click(bounds.x + bounds.width / 2, bounds.y + bounds.height / 2);
  await primary.getByRole("button", { name: "分割当前片段" }).click();
  await clipCount(primary, 2);
  await primary.getByRole("button", { name: "撤销", exact: true }).click();
  await clipCount(primary, 1);
  console.log("360px 竖屏通过登录、浏览、导入、分割与撤销。");

  const proxyURL = () => primary.getByTestId("preview-media").getAttribute("src");
  await eventually(proxyURL, src => src?.includes("_480.mp4"), "实际 HTTP 慢速下未切换到 480p");
  assert.ok(throttledSamples >= 2, "自动切换前应确认两次实际测速");
  await primary.getByText("预览设置", { exact: true }).click();
  const softwareEncoders = primary.getByText("软件编码（libx264）", { exact: true });
  await softwareEncoders.first().waitFor();
  assert.equal(await softwareEncoders.count(), 3, "设置中应显示普通导出、4K 和代理的实际软件编码");
  await primary.getByLabel("预览画质").selectOption("clear");
  await eventually(proxyURL, src => src?.includes(".mp4") && !src.includes("_480.mp4"), "手动 720p 未生效");
  await primary.reload();
  await openEditor(primary);
  await primary.getByText("预览设置", { exact: true }).click();
  assert.equal(await primary.getByLabel("预览画质").inputValue(), "clear");
  await primary.getByLabel("预览画质").selectOption("auto");
  await eventually(proxyURL, src => src?.includes("_480.mp4"), "恢复自动后未切换到 480p");
  console.log("真实 HTTP 限速触发 480p，手动画质切换和刷新保留通过。");

  const second = await signedIn(browser, 412);
  await openEditor(second);
  await second.getByText(/另一台设备正在编辑，本机只读/).waitFor();
  assert.equal(await second.getByRole("button", { name: "分割当前片段" }).isDisabled(), true);
  await second.getByRole("button", { name: "接管编辑" }).click();
  await primary.getByText(/另一台设备正在编辑，本机只读/).waitFor();
  assert.equal(await primary.getByRole("button", { name: "分割当前片段" }).isDisabled(), true);
  await second.getByTestId("tab-export").click();
  await second.getByLabel("分辨率").selectOption("480p");
  await second.getByRole("button", { name: "开始导出" }).click();
  const exported = await eventually(() => readJSON(second, base + "/export"), value => value.status === "done" && value.file,
    "生成成片失败", 45_000);
  assert.match(exported.file, /^\/files\/export\/\d+\.mp4$/);
  const downloadStatus = await second.evaluate(async (path) => {
    const response = await fetch(path);
    await response.body?.cancel();
    return response.status;
  }, exported.file);
  assert.equal(downloadStatus, 200);
  console.log("412px 竖屏通过接管编辑、旧设备只读与软件编码导出。");
} finally {
  await browser?.close();
  proxy.closeAllConnections();
  proxy.close();
}
