import assert from 'node:assert/strict';
import test from 'node:test';
import {fixture} from './fixture.mjs';

async function events(app) {
  const abort = new AbortController();
  const response = await fetch(app.url + '/api/events', {signal: abort.signal});
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '', latest;
  return {close: () => abort.abort(), async until(predicate) {
    const timer = setTimeout(() => abort.abort(), 20000);
    try {
      while (true) {
        const end = buffer.indexOf('\n\n');
        if (end >= 0) {
          const value = JSON.parse(buffer.slice(6, end)); latest=value; buffer = buffer.slice(end + 2);
          if (!value.switching && predicate(value)) return value;
        } else {
          const part = await reader.read(); if (part.done) throw Error('Stream closed'); buffer += part.value;
        }
      }
    } catch(error) {throw new Error(JSON.stringify({panel:latest?.state?.panel?.kind,rows:latest?.state?.panel?.rows?.map(r=>r.label),notice:latest?.state?.panel?.notice,summary:latest?.state?.panel?.summary}),{cause:error});} finally { clearTimeout(timer); }
  }};
}
async function action(app, body) {
  const response = await fetch(app.url + '/api/action', {method: 'POST', headers: {Origin: app.url, 'Content-Type': 'application/json'}, body: JSON.stringify(body)});
  assert.equal(response.status, 200, await response.text());
}

test('Memory & privacy exposes automatic synthesis, opt-out and review-first through the real backend', {timeout: 60000}, async () => {
  const app = await fixture({startInSide: true}); let live;
  try {
    live = await events(app);
    const initial = await live.until(v => v.connection === 'connected'), context = initial.context;
    await action(app, {op: 'navigate', context, route: '/memory'});
    let state = await live.until(v => v.state?.panel?.kind === 'memory' && v.state.panel.hints?.some(r => r.action.toLowerCase().includes('turn memory synthesis off')));
    assert.match(JSON.stringify(state.state.panel), /40 eligible saved items/);
    assert.match(JSON.stringify(state.state.panel), /Cloud models/);
    async function choose(label) {
      const hint = state.state.panel.hints.find(r => r.action.toLowerCase().includes(label));
      assert.ok(hint, label);
      await action(app, {op:'frame',context,frame:{type:'panel',key:hint.shortcut.toLowerCase(),panel:{id:state.state.panel.id,action:'key'}}});
    }
    await choose('turn memory synthesis off');
    state = await live.until(v => v.state?.panel?.hints?.some(r => r.action.toLowerCase().includes('turn memory synthesis on')));
    await choose('review synthesized notes first');
    state = await live.until(v => v.state?.panel?.hints?.some(r => r.action.toLowerCase().includes('use synthesized notes automatically')));
    await choose('use synthesized notes automatically');
    await live.until(v => v.state?.panel?.hints?.some(r => r.action.toLowerCase().includes('review synthesized notes first')) && v.state.panel.hints.some(r => r.action.toLowerCase().includes('turn memory synthesis off')));
  } finally { live?.close(); await app.close(); }
});
