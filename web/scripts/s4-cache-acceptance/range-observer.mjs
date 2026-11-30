export function installRangeObserver() {
  const selector = 'video[data-testid="preview-media"]';
  const clock = () => performance.timeOrigin + performance.now();
  const tracked = new Map();
  const events = [];
  const gestures = [];
  let gesture;
  let active;

  function snapshot(video) {
    if (!video) return null;
    if (!tracked.has(video)) tracked.set(video, { element: tracked.size + 1, generation: 0 });
    return { ...tracked.get(video), current: video.currentSrc || null,
      assigned: video.hasAttribute('src') ? video.src : null, attached: video.isConnected };
  }
  function record(kind, type, video, extra = {}) {
    const now = performance.now();
    const entry = { at: performance.timeOrigin + now, kind, type, owner: snapshot(video), ...extra };
    events.push(entry);
    entry.costMs = performance.now() - now;
  }
  function generation(video) {
    snapshot(video);
    tracked.get(video).generation++;
  }
  window.s4RangeOperation = (video, type, target) => {
    if (type === 'load') generation(video);
    record('app', type, video, { target });
  };
  const nativeFastSeek = HTMLMediaElement.prototype.fastSeek;
  if (nativeFastSeek) {
    HTMLMediaElement.prototype.fastSeek = function (time) {
      if (this instanceof HTMLVideoElement) window.s4RangeOperation(this, 'fastSeek', time);
      return nativeFastSeek.call(this, time);
    };
  }
  for (const type of ['emptied', 'loadstart', 'loadedmetadata', 'loadeddata', 'seeking', 'seeked',
    'progress', 'suspend', 'abort', 'error']) {
    document.addEventListener(type, e => {
      if (!(e.target instanceof HTMLVideoElement)) return;
      if (type === 'loadstart' || type === 'emptied') generation(e.target);
      record('native', type, e.target, { mediaTime: e.target.currentTime, ready: e.target.readyState });
    }, true);
  }
  function watchedVideos(node) {
    if (!(node instanceof Element)) return [];
    return node instanceof HTMLVideoElement ? [node] : node.querySelectorAll('video');
  }
  new MutationObserver(changes => {
    const now = performance.now();
    const before = events.length;
    for (const { attributeName, target, oldValue, addedNodes, removedNodes } of changes) {
      if (attributeName === 'src') {
        const video = target.closest('video');
        if (video) {
          generation(video);
          record('app', 'src', video, { oldValue, value: target.getAttribute('src') });
        }
      }
      for (const node of addedNodes) {
        for (const video of watchedVideos(node)) record('app', 'insert', video);
      }
      for (const node of removedNodes) {
        for (const video of watchedVideos(node)) record('app', 'remove', video);
      }
    }
    const next = document.querySelector(selector);
    if (active !== next) {
      active = next;
      record('app', 'active', active);
    }
    if (gesture?.down && !gesture.up) {
      gesture.mutations.push({ at: performance.timeOrigin + now, count: changes.length,
        recorded: events.length - before, costMs: performance.now() - now });
    }
  }).observe(document, { childList: true, subtree: true, attributes: true, attributeOldValue: true,
    attributeFilter: ['src', 'data-testid'] });
  for (const type of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel']) {
    document.addEventListener(type, e => {
      if (!gesture || gesture.up || (type !== 'pointerdown' && gesture.pointer !== e.pointerId)) return;
      const now = performance.now();
      const point = { at: performance.timeOrigin + now, x: e.clientX, y: e.clientY, type };
      if (type === 'pointerdown' || type === 'pointerup' || type === 'pointercancel') {
        point.active = snapshot(document.querySelector(selector));
        point.visibility = document.visibilityState;
      }
      if (type === 'pointerdown') {
        gesture.pointer = e.pointerId;
        gesture.down = point;
      } else if (type !== 'pointermove') {
        gesture.up = point;
      }
      gesture.points.push(point);
      point.costMs = performance.now() - now;
    }, true);
  }
  window.s4RangeArm = name => {
    gesture = { name, armedAt: clock(), points: [], mutations: [] };
    gestures.push(gesture);
  };
  window.s4RangeEvidence = () => ({ documentStarted: performance.timeOrigin, events, gestures });
}
