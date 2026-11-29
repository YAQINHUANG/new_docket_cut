// Runs inside Chromium. Use element identity plus a per-element load generation.
export function installPlaybackObserver() {
  const selector = 'video[data-testid="preview-media"]';
  const active = () => document.querySelector(selector);
  const clock = () => performance.timeOrigin + performance.now();
  const identities = new WeakMap();
  let nextId = 0;
  let trace;
  let pinned;
  let deadline;
  let timer;
  let frameRequest;
  let longTasks;
  let resolveTrace;

  function identity(video) {
    if (!identities.has(video)) identities.set(video, { element: ++nextId, generation: 0 });
    return identities.get(video);
  }
  function describe(video) {
    return video ? { ...identity(video), path: video.currentSrc ? new URL(video.currentSrc).pathname : null,
      src: video.getAttribute('src') } : null;
  }
  function visible(video) {
    const rect = video.getBoundingClientRect();
    return document.visibilityState === 'visible' && video.isConnected &&
      rect.width > 0 && rect.height > 0 && rect.right > 0 && rect.bottom > 0 && rect.left < innerWidth &&
      rect.top < innerHeight && getComputedStyle(video).visibility === 'visible' &&
      video.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  }
  function snapshot(video = active()) {
    if (!video) return null;
    const { totalVideoFrames, droppedVideoFrames } = video.getVideoPlaybackQuality();
    const bounds = trace?.budget.exposure ? video.getBoundingClientRect() : null;
    return { at: clock(), ...describe(video), mediaTime: video.currentTime, visible: visible(video),
      readyState: video.readyState, paused: video.paused, seeking: video.seeking, rate: video.playbackRate,
      pageVisibility: document.visibilityState, totalVideoFrames, droppedVideoFrames,
      ...(bounds && { bounds: [bounds.x, bounds.y, bounds.width, bounds.height] }) };
  }
  function event(type, video, extra) {
    if (!trace || trace.done || (video && video !== pinned && video !== active())) return;
    trace.events.push({ at: clock(), type, video: describe(video), active: describe(active()),
      visibility: document.visibilityState, ...extra });
  }
  function storeLongTasks(entries) {
    for (const { startTime, duration } of entries) {
      trace.longTasks.push({ at: performance.timeOrigin + startTime, duration });
    }
  }
  function finish() {
    clearTimeout(deadline);
    clearInterval(timer);
    if (frameRequest !== undefined) pinned.cancelVideoFrameCallback(frameRequest);
    if (longTasks) {
      storeLongTasks(longTasks.takeRecords());
      longTasks.disconnect();
    }
    trace.finish = snapshot();
    trace.done = true;
    resolveTrace(trace);
  }
  function frame(now, metadata) {
    trace.frames.push({ at: clock(), expectedAt: performance.timeOrigin + metadata.expectedDisplayTime,
      mediaTime: metadata.mediaTime, count: metadata.presentedFrames, decodeMs: metadata.processingDuration * 1000,
      callbackLagMs: now - metadata.expectedDisplayTime, ...describe(pinned) });
    frameRequest = pinned.requestVideoFrameCallback(frame);
  }
  function start(video) {
    pinned = video;
    trace.start = snapshot(video);
    clearTimeout(deadline);
    deadline = setTimeout(finish, trace.budget.windowMs);
    timer = setInterval(() => trace.samples.push({ at: clock(), video: snapshot() }), trace.budget.sampleMs);
    frameRequest = video.requestVideoFrameCallback(frame);
  }
  for (const type of ['play', 'playing', 'pause', 'waiting', 'stalled', 'seeking', 'seeked', 'loadstart',
    'emptied', 'loadedmetadata', 'loadeddata', 'canplay', 'suspend', 'ended', 'abort', 'error', 'ratechange']) {
    document.addEventListener(type, e => {
      const video = e.target;
      if (!(video instanceof HTMLVideoElement)) return;
      if (type === 'loadstart' || type === 'emptied') identity(video).generation++;
      event(type, video);
      if (type === 'playing' && trace?.clickAt && !trace.done && !trace.start && video === active()) start(video);
    }, true);
  }
  document.addEventListener('click', e => {
    if (trace && !trace.done && e.target.closest?.('button[aria-label="播放"]')) {
      trace.clickAt ??= clock();
      event('play click', active());
    }
  }, true);
  document.addEventListener('visibilitychange', () => event('visibilitychange'), true);
  window.addEventListener('pagehide', () => event('pagehide'), true);
  navigator.serviceWorker?.addEventListener('controllerchange', () => event('controllerchange'));
  let lastActive;
  new MutationObserver(records => {
    for (const mutation of records) {
      const { target, attributeName, oldValue, removedNodes } = mutation;
      if (attributeName === 'src') {
        const video = target.closest('video');
        if (video) {
          identity(video).generation++;
          event('source attribute', video, { oldValue, value: target.getAttribute('src') });
        }
      }
      if (attributeName === 'data-testid' && target === pinned && oldValue === 'preview-media') {
        event('active deselected', pinned);
      }
      if (pinned && [...removedNodes].some(node => node.contains(pinned))) event('element detached', pinned);
    }
    const video = active();
    if (video !== lastActive) {
      event('active changed', video);
      lastActive = video;
    }
  }).observe(document, { childList: true, subtree: true, attributes: true,
    attributeOldValue: true, attributeFilter: ['src', 'data-testid'] });

  window.s4MediaIdentity = describe;
  window.s4ContinuityLoad = video => {
    identity(video).generation++;
    event('media.load()', video);
  };
  window.s4ContinuityArm = budget => {
    pinned = null;
    frameRequest = undefined;
    trace = { budget, armedAt: clock(), armed: snapshot(), start: null, events: [], frames: [], samples: [], longTasks: [] };
    if (PerformanceObserver.supportedEntryTypes.includes('longtask')) {
      longTasks = new PerformanceObserver(list => storeLongTasks(list.getEntries()));
      longTasks.observe({ type: 'longtask' });
    }
    const result = new Promise(resolve => { resolveTrace = resolve; });
    window.s4ContinuityResult = () => result;
    deadline = setTimeout(finish, budget.startupMs);
  };
}
