// Service Worker for 手机视频编辑器 (切片41 PWA)
// 路由策略表（对抗性审核 P0-4 修复）：
// - /api/* /files/* /exports/* → NetworkOnly（不缓存动态数据，防切换项目看到旧视频）
// - ws://* / wss://* → 直接放行（WS 升级请求不能被 SW 拦截，P1-7 修复）
// - 静态 JS/CSS/字体（带哈希文件名）→ CacheFirst（不可变资源）
// - index.html → NetworkFirst（确保版本更新，P1-5 修复）
// - 其他 → 直接放行
// 哈希静态资源上限为 100 条，淘汰时保留离线首页引用的资源
// P2-6 修复：CacheFirst fetch 失败时优先返回缓存，无缓存时返回 503 离线提示

// v5.26: CACHE_NAME 与项目版本同步（v5.19 P1-2 修复后每版更新）。
// 每次发版必须同步此版本号，否则 Service Worker 不会触发 activate 清理旧缓存，
// 旧 SW 缓存的 JS 可能调用新后端 API 失败（如 v5.15 export cancel、v5.16 WS progress、v5.20 AI plan 异步轮询、v5.21 轻量 status 端点）。
// v5.33: 深色模式 + 无障碍增强，CSS/JS/HTML 变更需触发 SW 更新。
// v5.35: 闭合 v5.33 可接受现状项（CSP nonce + 数据可视化色变量化 + 密集工具栏响应式），
//        index.html / app.css / 组件 TSX 变更需触发 SW 更新。
// v5.36: 闭合 v5.35 P2 defer（CSP nonce 后端注入 + container query 改进 + 双源校验脚本），
//        index.html / app.css / csp_nonce.go / main.go 变更需触发 SW 更新。
// v5.39: 当前缓存优先、确定性上一版本回退与真实 44px 触控修复。
// v5.40: 支持实际 Vite 产物命名，保留上一版本的静态资源供已打开的标签使用。
// v5.41: 保护离线入口，动态请求跳过浏览器 HTTP 缓存。
const CACHE_NAME = 'v5.41-pwa-20261129';
const APP_SHELL_URL = new URL('/', self.location.origin);
const STATIC_ASSET_RE = /^\/assets\/[^/]+(?:-[\w-]{8,}|\.[0-9a-f]{8,})\.(js|css|woff2?|ttf|png|jpg|jpeg|svg|webp)$/i;
const MAX_CACHE_ENTRIES = 100; // P1-5 修复：缓存条目上限

function cacheVersion(name) {
  const match = /^v5\.(\d+)-pwa-/.exec(name);
  return match ? Number(match[1]) : -1;
}

function newestCacheFirst(a, b) {
  const versionDiff = cacheVersion(b) - cacheVersion(a);
  return versionDiff !== 0 ? versionDiff : b.localeCompare(a);
}

async function previousCacheNames() {
  return (await caches.keys()).filter((name) => name !== CACHE_NAME && cacheVersion(name) >= 0).sort(newestCacheFirst);
}

async function matchCurrentOrPrevious(request) {
  for (const name of [CACHE_NAME, ...await previousCacheNames()]) {
    const cache = await caches.open(name);
    const response = await cache.match(request);
    if (response) return response;
  }
}

function isStaticAsset(url) {
  return url.origin === self.location.origin && STATIC_ASSET_RE.test(url.pathname);
}

function shellAssets(html) {
  const assets = new Set();
  for (const match of html.matchAll(/\b(?:src|href)="([^"]+)"/g)) {
    const url = new URL(match[1], APP_SHELL_URL);
    if (isStaticAsset(url)) assets.add(url.href);
  }
  return assets;
}

// 首次打开时页面尚未被 worker 控制。在激活前缓存同一构建的首页和入口资源。
self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const response = await fetch(APP_SHELL_URL.href, { cache: 'reload' });
    if (!response.ok) throw new Error('应用首页加载失败');
    const assets = shellAssets(await response.clone().text());
    const entries = await Promise.all([...assets].map(async (url) => {
      const asset = await fetch(url, { cache: 'reload' });
      if (!asset.ok) throw new Error('应用入口资源加载失败');
      return [url, asset];
    }));
    const cache = await caches.open(CACHE_NAME);
    await Promise.all([[APP_SHELL_URL.href, response], ...entries].map(([url, res]) => cache.put(url, res)));
    await self.skipWaiting();
  })());
});

// 激活：清理旧缓存 + 立即接管客户端（P1-5 修复）
// P2-1 修复：保留一个最新的非当前缓存作为上一版本退化方案，避免旧页面懒加载 chunk 404
self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const otherKeys = await previousCacheNames();
    if (otherKeys.length > 1) {
      const toDelete = otherKeys.slice(1);
      await Promise.all(toDelete.map((k) => caches.delete(k)));
    }
    await self.clients.claim();
  })());
});

// 按 cache.keys() 顺序淘汰，非严格 LRU。保留缓存首页直接引用的启动资源。
async function trimCache(cache, max) {
  const keys = (await cache.keys()).filter((request) => isStaticAsset(new URL(request.url)));
  const excess = keys.length - max;
  if (excess <= 0) return;
  const shell = await cache.match(APP_SHELL_URL.href);
  const required = shellAssets(shell ? await shell.text() : '');
  const evictable = keys.filter((request) => !required.has(request.url));
  await Promise.all(evictable.slice(0, excess).map((request) => cache.delete(request)));
}

// fetch 路由策略（P0-4 修复：动态资源绝不缓存）
self.addEventListener('fetch', (event) => {
  const req = event.request;
  const url = new URL(req.url);

  // WS 升级请求直接放行（P1-7 修复：不能被 SW 拦截）
  if (req.url.startsWith('ws://') || req.url.startsWith('wss://')) {
    return;
  }

  // 只处理同源 GET 请求，其他方法（POST/DELETE/PUT）直接透传
  if (url.origin !== self.location.origin || req.method !== 'GET') {
    return;
  }

  // 动态资源：NetworkOnly。每次交由服务端校验会话，跳过浏览器 HTTP 缓存。
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/files/') || url.pathname.startsWith('/exports/')) {
    event.respondWith(fetch(req, { cache: 'no-store' }));
    return;
  }

  // 静态资源（带哈希文件名）：CacheFirst
  if (isStaticAsset(url)) {
    event.respondWith((async () => {
      const cached = await matchCurrentOrPrevious(req);
      if (cached) return cached;
      try {
        const res = await fetch(req);
        if (res && res.ok) {
          const cache = await caches.open(CACHE_NAME);
          await cache.put(req, res.clone());
          await trimCache(cache, MAX_CACHE_ENTRIES);
        }
        return res;
      } catch {
        return new Response('离线且无缓存', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
      }
    })());
    return;
  }

  // index.html：NetworkFirst。动态资源和未识别的路径不会进入 Cache Storage。
  if (url.pathname !== '/' && url.pathname !== '/index.html') return;
  event.respondWith((async () => {
    const key = APP_SHELL_URL.href;
    try {
      const res = await fetch(req);
      if (res.ok) {
        const cache = await caches.open(CACHE_NAME);
        await cache.put(key, res.clone());
        await trimCache(cache, MAX_CACHE_ENTRIES);
      }
      return res;
    } catch {
      return await matchCurrentOrPrevious(key)
        || new Response('离线模式', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    }
  })());
});
