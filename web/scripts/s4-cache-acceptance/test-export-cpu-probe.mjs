import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, mkdir, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { test } from 'node:test';
import { setTimeout } from 'node:timers/promises';
import { findSyntheticEncoder, encoderSnapshot, restrictEncoder } from './export-cpu-probe.mjs';

test('identifies and restricts only the disposable encoder owned by the runner', async () => {
  const root = await mkdtemp('/tmp/s4-encoder-fixture-');
  const stage = join(root, 'data/export-staging/1-fixture');
  await mkdir(stage, { recursive: true });
  const ffmpeg = spawn('ffmpeg', ['-nostdin', '-v', 'error', '-re', '-f', 'lavfi', '-i', 'testsrc2=s=64x64:r=25',
    '-t', '5', '-threads', '2', '-c:v', 'libx264', join(stage, 'out.mp4')], { stdio: 'ignore' });
  const exit = new Promise((resolve, reject) => ffmpeg.once('exit', resolve).once('error', reject));
  try {
    await setTimeout(500);
    assert.equal(await findSyntheticEncoder(process.pid, root, 2), null);
    const target = await findSyntheticEncoder(process.pid, root, 1);
    assert.equal(target?.pid, ffmpeg.pid);
    const before = await encoderSnapshot(target, process.pid);
    assert.ok(before.threads > 1);
    const cpu = await restrictEncoder(target, process.pid);
    const after = await encoderSnapshot(target, process.pid);
    assert.deepEqual(after.allowed, [cpu]);
    assert.equal(after.threads, before.threads);
  } finally {
    ffmpeg.kill();
    await exit;
    await rm(root, { recursive: true, force: true });
  }
});
