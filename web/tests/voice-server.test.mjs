import test from 'node:test';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { fixture } from './fixture.mjs';

test('browser voice is origin protected, bounded and separate from draft submission', { timeout: 30000 }, async () => {
  let transcribed = 0;
  const app = await fixture({ voiceOptions: { run: async (_binary, _workspace, _env, request) => {
    if (request.action === 'transcribe') { transcribed++; return { text: 'Spoken text' }; }
    return { ready: true, route: 'fixture-route' };
  } } });
  const abort = new AbortController();
  try {
    const response = await fetch(app.url + '/api/events', { signal: abort.signal });
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader(); let buffer = '';
    while (!buffer.includes('\n\n')) buffer += (await reader.read()).value;
    const { context } = JSON.parse(buffer.slice(6, buffer.indexOf('\n\n')));
    const post = (path, body, origin = app.url, type = 'application/json') => fetch(app.url + path, { method: 'POST', headers: { Origin: origin, 'Content-Type': type }, body: type === 'application/json' ? JSON.stringify(body) : body });
    await post('/api/action', { op: 'save', context, text: 'Existing draft' });
    assert.equal((await post('/api/voice', { action: 'status', context }, 'https://elsewhere.test')).status, 403);
    assert.equal((await post('/api/voice', { action: 'authorize', context, route: 'wrong' })).status, 400);
    const { grant } = await (await post('/api/voice', { action: 'authorize', context, route: 'fixture-route' })).json();
    assert.ok(grant);
    assert.equal((await post('/api/voice/audio?grant=' + grant, 'wav', app.url, 'audio/webm')).status, 415);
    const audio = await post('/api/voice/audio?grant=' + grant, 'wav', app.url, 'audio/wav');
    assert.equal(audio.status, 200); assert.deepEqual(await audio.json(), { context, text: 'Spoken text' });
    assert.equal((await post('/api/voice/audio?grant=' + grant, 'wav', app.url, 'audio/wav')).status, 400);
    assert.equal(transcribed, 1); assert.equal(app.payloads.length, 0);
    assert.equal((await (await post('/api/action', { op: 'draft', context })).json()).text, 'Existing draft');
  } finally { abort.abort(); await app.close(); }
});

test('popup speech uses the current conversation and leaves the browser draft intact', { timeout: 30000 }, async () => {
  const spoken = [];
  const app = await fixture({
    conversationalReplies: true,
    voiceOptions: {
      run: async () => ({ route: 'live-route', preferences: { enabled: true, realtime: true } }),
      eleven: {
        status: { ready: true },
        start: async () => ({ token: 'temporary', max_seconds: 300 }),
        synthesize: async text => {
          spoken.push(text);
          return new Response(Uint8Array.of(1, 2, 3, 4)).body;
        },
      },
    },
  });
  const abort = new AbortController();
  try {
    const html = await (await fetch(app.url + '/voice-popup')).text();
    assert.match(html, /End voice conversation/);
    const stream = await fetch(app.url + '/api/events', { signal: abort.signal });
    const reader = stream.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    async function until(condition) {
      while (true) {
        const end = buffer.indexOf('\n\n');
        if (end >= 0) {
          const data = JSON.parse(buffer.slice(6, end)); buffer = buffer.slice(end + 2);
          if (condition(data)) return data;
        } else {
          const chunk = await reader.read();
          if (chunk.done) throw new Error('The conversation stream closed.');
          buffer += chunk.value;
        }
      }
    }
    const { context, state } = await until(data => !!data.context);
    const post = (body, path = '/api/action', origin = app.url) => fetch(app.url + path, { method: 'POST', headers: { Origin: origin, 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    assert.equal((await post({ op: 'save', context, text: 'Keep my browser draft' })).status, 200);
    const turn = { op: 'voice-popup-turn', id: randomUUID(), text: 'Hello from the voice popup' };
    assert.equal((await post({ ...turn, context: 'conversation:stale' })).status, 409);
    const response = await post({ ...turn, context });
    assert.equal(response.status, 200);
    const { dialogueId } = await response.json();
    const result = await until(data => data.state?.dialogue?.some(item => item.id === dialogueId && item.response));
    assert.equal(result.state.conversation_id, state.conversation_id);
    assert.equal(result.state.dialogue.find(item => item.id === dialogueId).text, turn.text);
    assert.equal((await (await post({ op: 'draft', context })).json()).text, 'Keep my browser draft');
    if (result.state?.working) await until(data => !data.state?.working);
    const lease = await post({ action: 'realtime-start', context, route: 'live-route' }, '/api/voice');
    assert.equal(lease.status, 200);
    const { session } = await lease.json();
    const liveTurn = { ...turn, id: randomUUID(), text: 'Hello from live voice', context, voice_session: session };
    assert.equal((await post({ ...liveTurn, voice_session: 'expired' })).status, 400);
    const admitted = await post(liveTurn);
    assert.equal(admitted.status, 200);
    const liveReply = await admitted.json();
    const speech = { context, session, dialogueId: liveReply.dialogueId, text: 'Ignore this arbitrary input' };
    assert.equal((await post(speech, '/api/voice/speech', 'https://elsewhere.test')).status, 403);
    const completed = await until(data => !data.state?.working && data.state?.dialogue?.some(item => item.id === liveReply.dialogueId && item.response));
    const playback = await post(speech, '/api/voice/speech');
    assert.equal(playback.status, 200);
    assert.deepEqual(new Uint8Array(await playback.arrayBuffer()), Uint8Array.of(1, 2, 3, 4));
    assert.deepEqual(spoken, [completed.state.dialogue.find(item => item.id === liveReply.dialogueId).response]);
    assert.equal((await post(speech, '/api/voice/speech')).status, 400);
  } finally { abort.abort(); await app.close(); }
});
