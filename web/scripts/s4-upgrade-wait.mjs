export async function wait(predicate, description, timeout = 18000) {
  const started = performance.now();
  while (performance.now() - started < timeout) {
    const result = await predicate();
    if (result) return result;
    await new Promise(resolve => setTimeout(resolve, 100));
  }
  throw Error(description);
}

export function waitForPageCondition(tab, predicate, argument, description, timeout) {
  // Playwright's in-page waitForFunction tests a returned Promise for
  // truthiness before resolving it. Poll the evaluated value here instead.
  return wait(() => tab.evaluate(predicate, argument), description, timeout);
}
