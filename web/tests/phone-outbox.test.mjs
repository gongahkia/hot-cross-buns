import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { watchPhoneOutbox } from '../phone-outbox.mjs';

test('scheduled updates reach the phone once, across restarts and a recreated outbox', async () => {
  const root = await mkdtemp(join(tmpdir(), 'hcb-phone-outbox-'));
  try {
    const stateRoot = join(root, 'state'), userData = join(root, 'app');
    await mkdir(join(stateRoot, 'hot-cross-buns'), { recursive: true });
    const write = (items, next) => writeFile(join(stateRoot, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({ version: 1, next, items }));
    const item = (seq, id) => ({ seq, id, title: 'Job ' + id, body: 'Done ' + id });
    const sent = [];
    const start = () => watchPhoneOutbox({ stateRoot, userData, notify: message => { sent.push(message); }, interval: 60000 });

    const empty = join(root, 'empty');
    const first = watchPhoneOutbox({ stateRoot: empty, userData: join(root, 'app-empty'), notify: message => { sent.push(message); }, interval: 60000 });
    await first.tick();
    await mkdir(join(empty, 'hot-cross-buns'), { recursive: true });
    await writeFile(join(empty, 'hot-cross-buns', 'phone-outbox.json'), JSON.stringify({ version: 1, next: 2, items: [item(1, 'first')] }));
    await first.tick();
    first.stop();
    assert.deepEqual(sent.splice(0).map(m => m.tag), ['update:first'], 'the first update after a fresh start is pushed');

    await write([item(1, 'old')], 2);
    let watcher = start();
    await watcher.tick();
    assert.deepEqual(sent, [], 'updates from before the first start are not pushed');

    await write([item(1, 'old'), item(2, 'a'), item(3, 'b')], 4);
    await watcher.tick(); await watcher.tick();
    assert.deepEqual(sent.map(m => m.tag), ['update:a', 'update:b']);
    assert.equal(sent[0].title, 'Job a');
    watcher.stop();

    watcher = start();
    await watcher.tick();
    assert.equal(sent.length, 2, 'a restart does not repeat updates');
    await write([item(1, 'old'), item(2, 'a'), item(3, 'b'), item(4, 'c')], 5);
    await watcher.tick();
    assert.deepEqual(sent.map(m => m.tag).slice(2), ['update:c'], 'updates written while stopped are delivered after restart');

    await write([item(1, 'fresh')], 2);
    await watcher.tick();
    assert.equal(sent.at(-1).tag, 'update:fresh', 'a recreated outbox is read from the start');
    watcher.stop();
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});
