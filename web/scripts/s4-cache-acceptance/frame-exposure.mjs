// Core hit tests use Chromium's paint hit testing, including pointer-transparent layers.
const core = [[0.22, 0.25], [0.78, 0.25], [0.5, 0.5], [0.22, 0.75], [0.78, 0.75]];
const edge = [[0.5, 0.025], [0.5, 0.975]];
const selector = 'video[data-testid="preview-media"]';

export async function prepareExposure(page, cdp) {
  const initial = await page.evaluate(selector => {
    const video = document.querySelector(selector);
    if (!video) return { visible: false, bounds: null };
    const { x, y, width, height } = video.getBoundingClientRect();
    return { visible: document.visibilityState === 'visible' && video.checkVisibility({
      opacityProperty: true, visibilityProperty: true }), bounds: [x, y, width, height] };
  }, selector);
  const { root } = await cdp.send('DOM.getDocument', { depth: 0 });
  const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId, selector });
  const expected = nodeId ? (await cdp.send('DOM.describeNode', { nodeId })).node.backendNodeId : null;

  async function layer(backendNodeId) {
    const { object } = await cdp.send('DOM.resolveNode', { backendNodeId });
    try {
      const { result } = await cdp.send('Runtime.callFunctionOn', { objectId: object.objectId, returnByValue: true,
        functionDeclaration: String(function () {
          const node = this.nodeType === 1 ? this : this.parentElement;
          const area = node?.closest('[data-testid="preview-area"]');
          if (!node) return { kind: 'unverified-layer' };
          const role = node.getAttribute('role');
          const detail = { tag: node.tagName, id: node.id || null, role, label: node.closest('button')?.getAttribute('aria-label') };
          const panel = node.closest('[role="dialog"], [role="alertdialog"], dialog');
          let top = node;
          while (top.parentElement && top.parentElement !== area && area?.contains(top.parentElement)) top = top.parentElement;
          const timecode = top.parentElement === area && /^\d+:\d+\s*\(#\d+\)\s*\//.test(top.textContent.trim());
          if (area && !panel && (node.closest('button, [role="slider"]') || timecode ||
              (top.parentElement === area && top.querySelector('button[aria-label="播放"], button[aria-label="暂停"]')))) {
            return { kind: 'control', ...detail };
          }
          let layer = node;
          while (layer && layer !== area && layer !== document.body && !layer.contains(document.querySelector('[data-testid="preview-media"]'))) {
            const style = getComputedStyle(layer);
            if (style.opacity === '0') return { kind: 'unverified-layer', ...detail };
            if (panel || style.backgroundImage !== 'none' || !['transparent', 'rgba(0, 0, 0, 0)'].includes(style.backgroundColor) ||
                ['CANVAS', 'IMG', 'VIDEO', 'SVG'].includes(layer.tagName)) {
              return { kind: 'ui-cover', ...detail };
            }
            layer = layer.parentElement;
          }
          return { kind: 'unverified-layer', ...detail };
        }) });
      return result.value ?? { kind: 'unverified-layer' };
    } finally {
      await cdp.send('Runtime.releaseObject', { objectId: object.objectId });
    }
  }
  async function sample(includeEdges = false) {
    const at = Date.now();
    const began = performance.now();
    let hits = [];
    if (initial.visible && initial.bounds && expected) {
      const [x, y, width, height] = initial.bounds;
      const points = includeEdges ? [...core, ...edge] : core;
      hits = await Promise.all(points.map(async ([u, v], index) => {
        const point = { x: Math.round(x + u * width), y: Math.round(y + v * height) };
        const region = index < core.length ? 'core' : 'edge';
        try {
          const { backendNodeId } = await cdp.send('DOM.getNodeForLocation', { ...point, ignorePointerEventsNone: true });
          return { ...point, region, backendNodeId, ...(backendNodeId === expected ? { kind: 'video' } : await layer(backendNodeId)) };
        } catch (error) {
          return { ...point, region, kind: 'unobservable', detail: String(error) };
        }
      }));
    }
    return { at, costMs: performance.now() - began, hits };
  }
  return { initial, expected, sample };
}
