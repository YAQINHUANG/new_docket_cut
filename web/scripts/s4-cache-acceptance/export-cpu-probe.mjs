import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { readFile, readdir } from 'node:fs/promises';
import { basename, join } from 'node:path';
import { promisify } from 'node:util';
const exec = promisify(execFile);

async function procStat(pid) {
  const text = await readFile(`/proc/${pid}/stat`, 'utf8');
  const fields = text.slice(text.lastIndexOf(')') + 2).trim().split(/\s+/);
  return { state: fields[0], parent: Number(fields[1]), ticks: Number(fields[11]) + Number(fields[12]), birth: fields[19] };
}

async function whileAlive(read, fallback = null) {
  try { return await read(); } catch (error) {
    if (error.code === 'ENOENT' || error.code === 'ESRCH') return fallback;
    throw error;
  }
}

export async function findSyntheticEncoder(server, run, job) {
  assert(Number.isSafeInteger(server) && server > 1 && Number.isSafeInteger(job) && job > 0);
  let children;
  try {
    children = (await exec('ps', ['-o', 'pid=', '--ppid', String(server)])).stdout;
  } catch (error) {
    if (error.code === 1 && !error.stdout && !error.stderr) return null;
    throw error;
  }
  const pids = children.trim().split(/\s+/).filter(Boolean).map(Number);
  const found = [];
  for (const pid of pids) {
    const process = await whileAlive(async () => {
      const [stat, cmdline] = await Promise.all([procStat(pid), readFile(`/proc/${pid}/cmdline`, 'utf8')]);
      const args = cmdline.split('\0').filter(Boolean);
      if (stat.parent !== server || basename(args[0] || '') !== 'ffmpeg' || !args.includes('libx264') ||
          !args.some(arg => arg.startsWith(join(run, 'data', 'export-staging', `${job}-`)))) return null;
      const normalize = arg => arg.replaceAll(new RegExp(`(/data/export-staging/)${job}-[^/]+`, 'g'), '$1<job>');
      const mask = await threadMasks(pid);
      return { pid, birth: stat.birth, args: args.map(normalize), mask };
    });
    if (process) found.push(process);
  }
  assert(found.length <= 1, 'more than one encoder belongs to the synthetic export');
  return found[0] ?? null;
}

async function threadMasks(pid) {
  const tids = await readdir(`/proc/${pid}/task`);
  const masks = await Promise.all(tids.map(tid => whileAlive(async () => {
    const status = await readFile(`/proc/${pid}/task/${tid}/status`, 'utf8');
    return /^Cpus_allowed_list:\s+(.+)$/m.exec(status)?.[1]?.trim();
  })));
  return { threads: masks.filter(Boolean).length, allowed: [...new Set(masks.filter(Boolean))].sort() };
}

export async function encoderSnapshot(target, server) {
  return whileAlive(async () => {
    const stat = await procStat(target.pid);
    if (stat.parent !== server || stat.birth !== target.birth || stat.state === 'Z') return null;
    return { at: Date.now(), ticks: stat.ticks, ...(await threadMasks(target.pid)) };
  });
}

export async function restrictEncoder(target, server) {
  const snapshot = await encoderSnapshot(target, server);
  assert(snapshot && snapshot.threads > 1 && snapshot.allowed.length === 1);
  const tail = snapshot.allowed[0].split(',').at(-1);
  const cpu = Number(tail.split('-').at(-1));
  assert(Number.isSafeInteger(cpu));
  await exec('taskset', ['--all-tasks', '--pid', '--cpu-list', String(cpu), String(target.pid)]);
  return String(cpu);
}

export async function clockTicksPerSecond() {
  const ticks = Number((await exec('getconf', ['CLK_TCK'])).stdout.trim());
  assert(Number.isFinite(ticks) && ticks > 0);
  return ticks;
}
