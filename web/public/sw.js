// Service Worker for 手机视频编辑器 (切片41 PWA)
// 路由策略表（对抗性审核 P0-4 修复）：
// - /api/* /files/* /exports/* → NetworkOnly（不缓存动态数据，防切换项目看到旧视频）
// - ws://* / wss://* → 直接放行（WS 升级请求不能被 SW 拦截，P1-7 修复）
// - 静态 JS/CSS/字体（带哈希文件名）→ CacheFirst（不可变资源）
// - index.html → NetworkFirst（确保版本更新，P1-5 修复）
// - 其他 → NetworkFirst（默认不缓存）
// P1-5 修复：缓存条目上限 MAX_CACHE_ENTRIES=100，超过时按 LRU 策略驱逐最旧条目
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
const CACHE_NAME = 'v5.39-pwa-20260727';
const STATIC_ASSET_RE = /\.[0-9a-f]{8,}\.(js|css|woff2?|ttf|png|jpg|jpeg|svg|webp)$/i;
const MAX_CACHE_ENTRIES = 100; // P1-5 修复：缓存条目上限

function cacheVersion(name) {
  const match = /^v5\.(\d+)-pwa-/.exec(name);
  return match ? Number(match[1]) : -1;
}

function newestCacheFirst(a, b) {
  const versionDiff = cacheVersion(b) - cacheVersion(a);
  return versionDiff !== 0 ? versionDiff : b.localeCompare(a);
}

// 安装：跳过等待，立即激活（P1-5 修复：新版本立即生效）
self.addEventListener('install', (event) => {
  event.waitUntil(self.skipWaiting());
});

// 激活：清理旧缓存 + 立即接管客户端（P1-5 修复）
// P2-1 修复：保留一个最新的非当前缓存作为上一版本退化方案，避免旧页面懒加载 chunk 404
self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys();
    const otherKeys = keys.filter((k) => k !== CACHE_NAME);
    if (otherKeys.length > 1) {
      // 数值解析 v5.x，避免字典序把 v5.9 错判为比 v5.10 更新。
      otherKeys.sort(newestCacheFirst);
      const toDelete = otherKeys.slice(1);
      await Promise.all(toDelete.map((k) => caches.delete(k)));
    }
    await self.clients.claim();
  })());
});

// trimCache 驱逐最旧条目，确保缓存不超过 MAX_CACHE_ENTRIES (P1-5 修复)
// P2-3 修复：cache.keys() 顺序未定义，此处为粗略驱逐非严格 LRU
// 遍历缓存所有 request，按 keys() 返回顺序删除前 (length - max) 个条目
async function trimCache(cache, max) {
  const keys = await cache.keys();
  if (keys.length <= max) return;
  // cache.keys() 顺序未定义，此处为粗略驱逐非严格 LRU（实际驱逐行为不保证按访问时间）
  const toDelete = keys.length - max;
  for (let i = 0; i < toDelete; i++) {
    await cache.delete(keys[i]);
  }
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

  // 动态资源：NetworkOnly，绝不缓存（防切换项目看到旧视频/导出）
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/files/') || url.pathname.startsWith('/exports/')) {
    event.respondWith(fetch(req));
    return;
  }

  // 静态资源（带哈希文件名）：CacheFirst
  if (STATIC_ASSET_RE.test(url.pathname)) {
    event.respondWith((async () => {
      const cached = await caches.match(req);
      if (cached) return cached;
      try {
        const res = await fetch(req);
        if (res && res.ok) {
          const cache = await caches.open(CACHE_NAME);
          await cache.put(req, res.clone());
          // P1-5 修复：缓存条目上限 LRU 驱逐
          await trimCache(cache, MAX_CACHE_ENTRIES);
        }
        return res;
      } catch {
        // P2-2 修复：cached 在 try 前已声明且上方已早返回（真值则不会进入 try）
        // 故 catch 中 cached 必为空，原 catch 块的 cached 早返回判断为死代码已删除
        // P2-6 修复：fetch 失败且无缓存可返回，返回 503 离线提示
        return new Response('离线且无缓存', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
      }
    })());
    return;
  }

  // index.html 及其他：NetworkFirst（确保版本更新）
  event.respondWith((async () => {
    try {
      const res = await fetch(req);
      if (res && res.ok) {
        const cache = await caches.open(CACHE_NAME);
        await cache.put(req, res.clone());
        // P1-5 修复：缓存条目上限 LRU 驱逐
        await trimCache(cache, MAX_CACHE_ENTRIES);
      }
      return res;
    } catch {
      // 首页/导航必须优先当前版本，避免 CacheStorage 创建顺序返回旧 index.html。
      const currentCache = await caches.open(CACHE_NAME);
      const current = await currentCache.match(req);
      if (current) return current;
      // 当前缓存缺失时，才按数值版本从新到旧确定性回退。
      const previousNames = (await caches.keys())
        .filter((name) => name !== CACHE_NAME && cacheVersion(name) >= 0)
        .sort(newestCacheFirst);
      for (const name of previousNames) {
        const previous = await caches.open(name);
        const cached = await previous.match(req);
        if (cached) return cached;
      }
      // 离线且无缓存：返回空白兜底避免白屏
      return new Response('离线模式', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    }
  })());
});
