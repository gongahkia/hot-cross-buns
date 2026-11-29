import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';
import test from 'node:test';
import { journeyPrompts, workJourneyFixture } from './work-journey-fixture.mjs';

async function events(app) {
  const abort = new AbortController();
  const response = await fetch(app.url+'/api/events',{signal:abort.signal});
  assert.equal(response.status,200);
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  let latest;
  return {
    close:() => abort.abort(),
    async until(predicate, label) {
      const timeout = setTimeout(() => abort.abort(), 20000);
      try {
        for (;;) {
          const end = buffer.indexOf('\n\n');
          if (end < 0) {
            const chunk = await reader.read();
            if (chunk.done) throw new Error('Event stream ended');
            buffer += chunk.value;
            continue;
          }
          latest = JSON.parse(buffer.slice(6,end));
          buffer = buffer.slice(end+2);
          if (!latest.switching && predicate(latest)) return latest;
        }
      } catch (cause) {
        throw new Error(label+': '+JSON.stringify({
          issue:latest?.issue, status:latest?.state?.status,
          messages:latest?.state?.messages?.slice(-4).map(message => message.text),
        }), {cause});
      } finally {
        clearTimeout(timeout);
      }
    },
  };
}

async function action(app, body, expected = 200) {
  const response = await fetch(app.url+'/api/action',{
    method:'POST', headers:{'Content-Type':'application/json', Origin:app.url},
    body:JSON.stringify(body),
  });
  assert.equal(response.status,expected,response.ok ? undefined : await response.text());
  return response;
}

function send(app, context, text) {
  return action(app,{op:'send',context,id:randomUUID(),text,files:[]});
}

for (const [journey, result, filename] of [
  ['understanding','Page 2 says'],
  ['document','Created handover.docx','handover.docx'],
  ['pdf','Created handover.pdf','handover.pdf'],
  ['workbook','Created inventory.xlsx','inventory.xlsx'],
  ['presentation','Created briefing.pptx','briefing.pptx'],
  ['delegation','Both specialists verified 12 + 34 = 46 entries.'],
  ['coding','Coding fixture review is ready.'],
]) {
  test('foreground Work journey: '+journey,{timeout:45000,skip:journey==='coding' && process.platform==='win32'},async () => {
    const app = await workJourneyFixture();
    let live;
    try {
      live = await events(app);
      const initial = await live.until(s => s.state?.primary,'initial chat');
      await send(app,initial.context,journeyPrompts[journey]);
      const done = await live.until(s => !s.state?.running && s.state?.messages.some(m =>
        m.activity?.state === 'failed' || m.text?.includes(result) &&
        (!(filename || journey==='coding') || (m.bundle || s.state.latestBundle)?.Artifacts?.length)),journey);
      const message = done.state.messages.findLast(m => m.text?.includes(result));
      assert.ok(message, JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
      assert.equal(message.activity?.state,'completed');
      if (filename || journey==='coding') {
        const bundle = message.bundle || done.state.latestBundle;
        const file = bundle?.Artifacts?.find(item => item.Valid && (filename ? item.Path===filename : item.Path.endsWith('.patch')));
        assert.ok(file, JSON.stringify(bundle?.Artifacts));
        const ref = {kind:'output',bundle:bundle.Path,path:file.Path};
        const downloaded = Buffer.from(await (await action(app,{op:'download',context:done.context,ref})).arrayBuffer());
        if (journey==='pdf') {
          assert.equal(downloaded.subarray(0,5).toString(),'%PDF-');
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          assert.equal(view.kind,'pdf');
          assert.match(view.data,/^data:image\/png;base64,/);
        } else if (filename) {
          assert.equal(downloaded.subarray(0,2).toString(),'PK');
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          const expected = {document:/Review the 46 fixture entries/,workbook:/Inventory/,presentation:/46 entries in two groups/};
          assert.match(JSON.stringify(view),expected[journey]);
          if (journey==='document' || journey==='workbook') {
            const { operations } = await (await action(app,{op:'agent-changes',context:done.context})).json();
            const edit = operations.find(op => op.resources?.some(item => item.path===filename));
            assert.ok(edit,JSON.stringify(operations));
            assert.equal(view.replay?.id,edit.id);
            const replay = await (await action(app,{op:'agent-changes',context:done.context,id:edit.id,path:filename})).json();
            if (journey==='workbook') {
              const total = replay.sheets.find(sheet => sheet.name==='Inventory').changes.find(change => change.address==='B4');
              assert.equal(total.formula,true);
              assert.equal(total.after.formula,'SUM(B2:B3)');
              assert.equal(total.before,null);
            } else {
              assert.equal(replay.extracted,true);
              assert.match(replay.newText,expected.document);
            }
            await action(app,{op:'agent-changes',context:'stale-context',id:edit.id,path:filename},409);
          }
        } else {
          assert.match(downloaded.toString(),/\+export const greet = \(\) => "hello"/);
          assert.equal(await readFile(join(app.workspace,'greeting.js'),'utf8'),'export const greet = () => "hi";\n');
          const { operations } = await (await action(app,{op:'agent-changes',context:done.context})).json();
          const edit = operations.find(op => op.resources?.some(item => item.path==='greeting.js'));
          assert.ok(edit, JSON.stringify(operations));
          const replay = await (await action(app,{op:'agent-changes',context:done.context,id:edit.id,path:'greeting.js'})).json();
          assert.equal(replay.oldText,'export const greet = () => "hi";\n');
          assert.equal(replay.newText,'export const greet = () => "hello";\n');
          const execution = operations.find(op => op.command?.argv?.[0]==='git');
          assert.equal(execution?.command.exit_code,0);
          const command = await (await action(app,{op:'agent-changes',context:done.context,id:execution.id})).json();
          assert.equal(command.state,'committed');
          assert.equal(command.command.output,'');
        }
      }
    } catch (cause) {
      const transcript = app.payloads.at(-1)?.messages?.filter((m,i,all) => i < 26 || i === all.length-1);
      const calls = transcript?.map(m => ({
        role:m.role, calls:m.tool_calls?.map(c=>c.function.name), tool:m.tool_call_id,
        content:m.role!=='system' && typeof m.content==='string' ? m.content.slice(0,420) : undefined,
      }));
      throw new Error(journey+' model transcript: '+JSON.stringify(calls),{cause});
    } finally {
      live?.close();
      await app.close();
    }
  });
}

test('active work process death keeps its request interrupted without model replay',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.interruption);
    await live.until(s=>s.state?.running && s.activity?.stages?.some(item=>item.status==='completed') || app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='read')),'tool result observed');
    app.crashBackend();
    const disconnected = await live.until(s=>s.connection==='disconnected','backend death');
    const calls = app.payloads.length;
    app.release();
    await action(app,{op:'reconnect',context:disconnected.context});
    const recovered = await live.until(s=>s.connection==='connected' && !s.state?.running && s.state?.queue?.some(q=>q.interrupted),'retained interrupted request');
    assert.equal(recovered.context,initial.context);
    assert.equal(app.payloads.length,calls);
  } finally {
    live?.close();
    await app.close();
  }
});

test('process death after approved dispatch surfaces one uncertain receipt and rejects replay',{timeout:45000},async () => {
  let count = 0;
  const received = Promise.withResolvers();
  const sink = createServer(async (request,response) => {
    const chunks = [];
    for await (const chunk of request) chunks.push(chunk);
    count++;
    received.resolve(JSON.parse(Buffer.concat(chunks).toString()));
    // Close the test server after the runtime dies. This simulates an accepted
    // request whose reply is lost without touching an external service.
    response.on('error',() => {});
  });
  await new Promise(resolve => sink.listen(0,'127.0.0.1',resolve));
  let live, app;
  try {
    app = await workJourneyFixture({
      settings:{connectors:[{
        version:1,id:'fixture',name:'Fixture webhook',kind:'http_webhook',
        resource:'http://127.0.0.1:'+sink.address().port,authentication:'none',
      }]},
      queuedRequests:[{text:journeyPrompts.dispatch,options:{Mode:'act',ConnectorIDs:['fixture'],MaxSteps:8}}],
    });
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary && s.state?.queue?.length,'initial chat with queued action');
    await action(app,{op:'frame',context:initial.context,frame:{
      type:'queue',queue:{action:'run',request_id:randomUUID(),id:initial.state.queue[0].id},
    }});
    const review = await live.until(s=>s.state?.approval,'exact action review');
    assert.equal(count,0);
    await action(app,{op:'approve',context:review.context,id:review.state.approval.id,approved:true});
    const deadline = AbortSignal.timeout(8000);
    const posted = await Promise.race([
      received.promise,
      new Promise((_,reject) => deadline.addEventListener('abort',() => reject(new Error('No approved request arrived')),{once:true})),
    ]);
    assert.match(JSON.stringify(posted),/fixture-only/);
    app.crashBackend();
    const disconnected = await live.until(s=>s.connection==='disconnected','backend death');
    await action(app,{op:'reconnect',context:disconnected.context});
    const reopened = await live.until(s=>s.connection==='connected' && s.state?.queue?.some(q=>q.interrupted),'reopened interrupted request');
    const details = await (await action(app,{op:'task-inspect',context:reopened.context})).json();
    assert.equal(details.receipts.length,1);
    assert.equal(details.receipts[0].uncertain,true);
    assert.equal(details.receipts[0].live,false);
    const queued = reopened.state.queue.find(q=>q.interrupted);
    await action(app,{op:'frame',context:reopened.context,frame:{
      type:'queue',queue:{action:'run',request_id:randomUUID(),id:queued.id},
    }},409);
    assert.equal(count,1);
  } finally {
    live?.close();
    sink.closeAllConnections();
    await new Promise(resolve => sink.close(resolve));
    await app?.close();
  }
});
