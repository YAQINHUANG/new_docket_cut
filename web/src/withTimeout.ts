/**
 * 包装 Promise，超时后 reject。
 * 超时后底层 Promise 仍在运行（不取消），但调用方会收到 rejection。
 * @param promise 原始 Promise
 * @param ms 超时毫秒
 * @returns 包装后的 Promise
 */
export function withTimeout<T>(promise: Promise<T>, ms: number): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(`Timeout after ${ms}ms`)), ms);
    promise.then(
      (val) => { clearTimeout(timer); resolve(val); },
      (err) => { clearTimeout(timer); reject(err); },
    );
  });
}
