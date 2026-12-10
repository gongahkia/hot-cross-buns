import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { join } from 'node:path';

// Scheduled jobs run in the Go supervisor, which records each delivered update
// in <state>/hot-cross-buns/phone-outbox.json (cmd/hot-cross-buns/phone_outbox.go)
// after applying the Notifications setting, quiet hours and mute rules. This
// watcher sends each new entry to paired phones once. Its position is kept in
// the web user data, so a restart neither repeats nor skips updates; on first
// use it starts after the updates already listed.
export function watchPhoneOutbox({ stateRoot, userData, notify, interval = 5000 }) {
  const source = join(stateRoot, 'hot-cross-buns', 'phone-outbox.json');
  const cursorFile = join(userData, 'phone-outbox-cursor.json');
  let cursor, inflight, stopped = false;

  async function readJSON(path) {
    try { return JSON.parse(await readFile(path, 'utf8')); }
    catch (error) { if (error.code === 'ENOENT' || error instanceof SyntaxError) return undefined; throw error; }
  }
  async function save(value) {
    await mkdir(userData, { recursive: true, mode: 0o700 });
    const temporary = cursorFile + '.tmp';
    await writeFile(temporary, JSON.stringify({ version: 1, seq: value }), { mode: 0o600 });
    await rename(temporary, cursorFile);
  }

  // Overlapping calls share the pass in progress.
  function tick() {
    if (stopped) return Promise.resolve();
    return inflight ??= pass().finally(() => { inflight = undefined; });
  }

  async function pass() {
    try {
      if (cursor === undefined) {
        const saved = await readJSON(cursorFile);
        if (Number.isSafeInteger(saved?.seq)) cursor = saved.seq;
      }
      const outbox = await readJSON(source);
      // No outbox yet: every update the supervisor writes from now on is new.
      if (outbox === undefined && cursor === undefined) { cursor = 0; await save(cursor); return; }
      if (outbox?.version !== 1 || !Array.isArray(outbox.items)) return;
      const items = outbox.items.filter(item => Number.isSafeInteger(item?.seq) && typeof item.id === 'string').sort((a, b) => a.seq - b.seq);
      const latest = items.at(-1)?.seq ?? 0;
      if (cursor === undefined) { cursor = latest; await save(cursor); return; }
      // A recreated outbox starts numbering again; everything in it is new.
      if (latest < cursor) cursor = 0;
      for (const item of items) {
        if (item.seq <= cursor) continue;
        await notify({ title: String(item.title || 'Scheduled update').slice(0, 120), body: String(item.body || 'Open Hot Cross Buns to see the update.').slice(0, 240), tag: 'update:' + item.id });
        cursor = item.seq;
        await save(cursor);
      }
    } catch (error) {
      console.error('Could not read scheduled updates for paired phones: ' + error.message);
    }
  }

  const timer = setInterval(tick, interval);
  timer.unref?.();
  tick();
  return { tick, stop() { stopped = true; clearInterval(timer); } };
}
