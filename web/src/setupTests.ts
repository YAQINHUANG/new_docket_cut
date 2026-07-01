import "@testing-library/jest-dom";

// jsdom 未实现 ResizeObserver，提供最小化 polyfill 供组件测试使用
class ResizeObserver {
  private cb: ResizeObserverCallback;
  constructor(cb: ResizeObserverCallback) {
    this.cb = cb;
  }
  observe() {
    // 立即触发一次回调，模拟初始尺寸测量
    this.cb([], this);
  }
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver = ResizeObserver as unknown as typeof globalThis.ResizeObserver;

// jsdom 的 requestAnimationFrame 通过 setTimeout 异步模拟，会导致依赖 rAF 节流的组件
// (如 Timeline.drawRafRef、PreviewPlayer.seekRafRef) 在测试中断言同步绘制失败。
// 测试环境改为同步执行 cb，节流在真实浏览器中仍生效；cancelAnimationFrame 置为 no-op。
globalThis.requestAnimationFrame = (cb: FrameRequestCallback) => {
  cb(performance.now());
  return 0;
};
globalThis.cancelAnimationFrame = () => {};
