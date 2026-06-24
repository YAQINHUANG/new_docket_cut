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
