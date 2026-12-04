import test from 'node:test';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { Readable } from 'node:stream';
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { capture } from '../../scripts/capture.mjs';
import { fixture } from './fixture.mjs';

async function events(app) {
  const abort = new AbortController();
  const response = await fetch(app.url + '/api/events', { signal: abort.signal });
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  return {
    close: () => abort.abort(),
    async until(predicate) {
      for (;;) {
        const end = buffer.indexOf('\n\n');
        if (end >= 0) {
          const frame = buffer.slice(0, end);
          buffer = buffer.slice(end + 2);
          const data = frame.startsWith('data: ') ? JSON.parse(frame.slice(6)) : frame;
          if (predicate(data)) return data;
        } else {
          const { value, done } = await reader.read();
          if (done) throw new Error('The conversation stream closed.');
          buffer += value;
        }
      }
    },
  };
}

function action(app, context, body) {
  return fetch(app.url + '/api/action', {
    method: 'POST', headers: { Origin: app.url, 'Content-Type': 'application/json' },
    body: JSON.stringify({ context, ...body }),
  });
}

test('quick capture retains the draft and signals the current chat without sending', { timeout: 90000 }, async () => {
  const app = await fixture({ prepareWorkspace: async workspace => {
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR4nGNgAAAAAgABSK+kcQAAAABJRU5ErkJggg==', 'base64');
    await writeFile(join(workspace, 'screenshot.png'), png);
  } });
  const stream = await events(app);
  try {
    const { context } = await stream.until(state => state.connection === 'connected');
    assert.equal((await action(app, context, { op: 'save', text: 'Keep these typed words.' })).status, 200);
    const source = 'https://example.test/report';
    const result = await capture({ origin: app.url, mode: 'text', source, input: Readable.from([Buffer.from('Selected words.')]) });
    assert.equal(result.text, 'Keep these typed words.');
    assert.equal(result.uploads[0].name, 'captured-selection.md');
    await stream.until(frame => typeof frame === 'string' && frame === 'event: capture\ndata: ' + JSON.stringify(context));
    await capture({ origin: app.url, mode: 'url', value: source });
    await capture({ origin: app.url, mode: 'file', value: join(app.workspace, 'screenshot.png') });
    const draft = await (await action(app, context, { op: 'draft' })).json();
    assert.deepEqual(draft.uploads.map(file => file.name), ['captured-selection.md', 'captured-page.md', 'screenshot.png']);
    assert.equal(draft.text, 'Keep these typed words.');
    assert.equal(app.payloads.length, 0);
  } finally { stream.close(); await app.close(); }
});

test('spoken guidance and stop reach only the exact live owner and leave the typed draft', { timeout: 90000 }, async () => {
  const app = await fixture({ inlineWork: true });
  const stream = await events(app);
  try {
    const { context } = await stream.until(state => state.connection === 'connected');
    app.block();
    const work = await action(app, context, { op: 'send', id: randomUUID(), text: 'Inspect this local project.', files: [] });
    assert.equal(work.status, 200);
    const { voiceControl } = await stream.until(state => state.voiceCanGuide === true);
    assert.equal((await action(app, context, { op: 'save', text: 'My separate typed draft' })).status, 200);
    const voice = { op: 'voice-popup-turn', id: randomUUID(), text: 'Focus on the important evidence.' };
    const stale = await action(app, context, { ...voice, voice_control: '0'.repeat(64) });
    assert.equal(stale.status, 409);
    const guided = await action(app, context, { ...voice, voice_control: voiceControl });
    assert.equal(guided.status, 200, await guided.clone().text());
    const receipt = await guided.json();
    assert.match(receipt.controlReply, /guidance/);
    assert.deepEqual(await (await action(app, context, { ...voice, voice_control: voiceControl })).json(), receipt);
    const stop = await action(app, context, { op: 'voice-popup-turn', id: randomUUID(), text: 'Stop this task.', voice_control: voiceControl });
    assert.equal(stop.status, 200, await stop.clone().text());
    assert.match((await stop.json()).controlReply, /Stopping/);
    const draft = await (await action(app, context, { op: 'draft' })).json();
    assert.equal(draft.text, 'My separate typed draft');
  } finally { stream.close(); await app.close(); }
});
