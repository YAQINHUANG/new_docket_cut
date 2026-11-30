// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest';
import { waitForPageCondition } from './s4-upgrade-wait.mjs';

const tab = {
  evaluate: async (predicate, argument) => predicate(argument),
  // Playwright's in-page poll treats a returned Promise as truthy, then
  // resolves its handle with the eventual value, even if that value is false.
  waitForFunction: async (predicate, argument) => predicate(argument),
};

afterEach(() => vi.useRealTimers());

describe('S4 upgrade page readiness', () => {
  it('does not proceed until an async condition becomes ready', async () => {
    vi.useFakeTimers({ toFake: ['performance', 'setTimeout'] });
    const predicate = vi.fn()
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(false)
      .mockImplementation(async cache => ({ cache }));
    const completed = vi.fn();
    const result = waitForPageCondition(tab, predicate, 'candidate-cache', 'candidate controls the page')
      .then(completed);

    await vi.advanceTimersByTimeAsync(199);
    expect(completed).not.toHaveBeenCalled();
    expect(predicate).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(1);
    await result;
    expect(completed).toHaveBeenCalledExactlyOnceWith({ cache: 'candidate-cache' });
  });

  it('fails at the deadline when an async condition remains false', async () => {
    vi.useFakeTimers({ toFake: ['performance', 'setTimeout'] });
    const predicate = vi.fn(async () => false);
    const result = waitForPageCondition(tab, predicate, undefined, 'old warm chunk did not load', 200)
      .then(() => undefined, error => error.message);

    await vi.advanceTimersByTimeAsync(200);
    expect(await result).toBe('old warm chunk did not load');
    expect(predicate).toHaveBeenCalledTimes(2);
  });
});
