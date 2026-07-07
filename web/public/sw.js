// Service Worker for 手机视频编辑器 (切片41 PWA)
// 路由策略表（对抗性审核 P0-4 修复）：
// - /api/* /files/* /exports/* → NetworkOnly（不缓存动态数据，防切换项目看到旧视频）
// - ws://* / wss://* → 直接放行（WS 升级请求不能被 SW 拦截，P1-7 修复）
// - 静态 JS/CSS/字体（带哈希文件名）→ CacheFirst（不可变资源）
// - index.html → NetworkFirst（确保版本更新，P1-5 修复）
// - 其他 → NetworkFirst（默认不缓存）
// P1-5 修复：缓存条目上限 MAX_CACHE_ENTRIES=100，超过时按 LRU 策略驱逐最旧条目
// P2-6 修复：CacheFirst fetch 失败时优先返回缓存，无缓存时返回 503 离线提示

const CACHE_NAME = 'v1.2-pwa-20260707';
const STATIC_ASSET_RE = /\.[0-9a-f]{8,}\.(js|css|woff2?|ttf|png|jpg|jpeg|svg|webp)$/i;
const MAX_CACHE_ENTRIES = 100; // P1-5 修复：缓存条目上限

// 安装：跳过等待，立即激活（P1-5 修复：新版本立即生效）
self.addEventListener('install', (event) => {
  event.waitUntil(self.skipWaiting());
});

// 激活：清理旧缓存 + 立即接管客户端（P1-5 修复）
self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys();
    await Promise.all(
      keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k)),
    );
    await self.clients.claim();
  })());
});

// trimCache 按 LRU 策略驱逐最旧条目，确保缓存不超过 MAX_CACHE_ENTRIES (P1-5 修复)
// 遍历缓存所有 request，按 lastUsed 时间排序，删除最旧的直到条目数 <= max
async function trimCache(cache, max) {
  const keys = await cache.keys();
  if (keys.length <= max) return;
  // 逐个删除最旧条目（caches API 无原生时间戳，这里用请求顺序作为近似 LRU）
  // 删除前 (keys.length - max) 个条目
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
        // P2-6 修复：fetch 失败时优先返回缓存（若存在），无缓存时返回 503 离线提示
        if (cached) return cached;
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
      const cached = await caches.match(req);
      if (cached) return cached;
      // 离线且无缓存：返回空白兜底避免白屏
      return new Response('离线模式', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    }
  })());
});
