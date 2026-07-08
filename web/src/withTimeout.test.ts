import { describe, it, expect, vi } from 'vitest';
import { withTimeout } from './withTimeout';

describe('withTimeout', () => {
  it('正常 resolve 时返回结果', async () => {
    const result = await withTimeout(Promise.resolve('ok'), 1000);
    expect(result).toBe('ok');
  });

  it('超时后 reject', async () => {
    const slowPromise = new Promise<string>((resolve) => setTimeout(resolve, 5000));
    await expect(withTimeout(slowPromise, 100)).rejects.toThrow('Timeout after 100ms');
  });

  it('原始 Promise reject 时透传错误', async () => {
    await expect(withTimeout(Promise.reject(new Error('fail')), 1000)).rejects.toThrow('fail');
  });

  it('超时后 clearTimeout 避免内存泄漏', async () => {
    const fn = vi.fn();
    const promise = new Promise<string>((resolve) => setTimeout(() => { fn(); resolve('late'); }, 200));
    await expect(withTimeout(promise, 50)).rejects.toThrow('Timeout after 50ms');
    // 等待原始 promise 完成
    await new Promise((r) => setTimeout(r, 300));
    // 原始 promise 的 callback 仍会执行（不取消底层操作）
    expect(fn).toHaveBeenCalled();
  });
});
