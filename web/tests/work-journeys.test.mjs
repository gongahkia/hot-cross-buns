import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { readFile, readdir, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { join } from 'node:path';
import test from 'node:test';
import { parseUnifiedDiff } from '../public/unified-diff.mjs';
import { journeyPrompts, workJourneyFixture } from './work-journey-fixture.mjs';
import { fixture } from './fixture.mjs';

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
          activity:latest?.activity?.map(item=>({id:item.id,status:item.status})),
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

test('compact chat totals selected table rows with native evidence', {timeout:45000}, async () => {
  const app = await fixture({contextWindow:16384,introductionStatus:'skipped',inlineWork:true,
    settings:{inference_mode:'local_only'},respond(request,{classification,decision}) {
      assert.equal(decision,false);
      if (classification) return {role:'assistant',content:'{"mode":"inspect"}'};
      const result = request.messages.find(message => message.role === 'tool' && message.tool_call_id === 'sum');
      if (!result) {
        assert.ok(request.tools.some(tool => tool.function.name === 'sum_table'));
        assert.ok(!request.tools.some(tool => tool.function.name === 'work_write_workbook'));
        return {role:'assistant',tool_calls:[{id:'sum',type:'function',function:{name:'sum_table',arguments:JSON.stringify({
          path:'input/1/invoices.csv',column:'value',where:{region:'west',state:'settled'},
        })}}]};
      }
      const value = JSON.parse(result.content);
      assert.deepEqual(value.result.matches.map(item=>item.row),[2,5,6]);
      assert.equal(value.result.rows_checked,5);
      assert.equal(value.result.total,'11.15');
      assert.ok(value.evidence_references?.length);
      return {role:'assistant',content:'Verified settled west total: '+value.result.total};
    },
  });
  let live;
  try {
    live = await events(app);
    const {context} = await live.until(s=>s.state?.primary,'initial chat');
    const response = await fetch(app.url+'/api/attachment?'+new URLSearchParams({context,name:'invoices.csv'}),{
      method:'POST',headers:{Origin:app.url,'Content-Type':'application/octet-stream'},
      body:'region,state,value\nwest,settled,4.10\nwest,open,30\neast,settled,20\nwest,settled,7.20\nwest,settled,-0.15\n',
    });
    assert.equal(response.status,200);
    const {uploads} = await response.json();
    await action(app,{op:'send',context,id:randomUUID(),files:uploads.map(file=>file.id),
      text:'From the attached CSV, give me the exact total for settled invoices in the west region and show the included rows.'});
    const done = await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Verified settled west total: 11.15')),'native table total');
    assert.equal(done.state.latestBundle?.Artifacts?.length || 0,0);
    assert.ok(!done.state.approval);
  } finally {
    live?.close();
    await app.close();
  }
});

for (const contextWindow of [16384, 131072]) {
  test(`explicit calculation uses native tools on a ${contextWindow} context profile`, {timeout:45000}, async () => {
    const actual = [];
    const app = await fixture({contextWindow, introductionStatus:'skipped', inlineWork:true,
      respond(request, {classification, decision}) {
        assert.equal(decision, false, 'an explicit directive reached conversational routing');
        assert.equal(classification, false, 'a read-only calculation reached mode classification');
        const current = request.messages.findLastIndex(message => message.role === 'user');
        const result = request.messages.slice(current + 1).find(message => message.role === 'tool');
        if (result) {
          const output = JSON.parse(result.content);
          assert.equal(output.ok, true);
          actual.push(output.result);
          return {role:'assistant', content:output.result.overlaps ? 'The visit overlaps.' : 'The corrected intervals do not overlap.'};
        }
        const focused = contextWindow === 16384;
        const name = focused ? 'calculate_overlap' : 'calculate';
        assert.ok(request.tools.some(tool => tool.function.name === name), 'calculator unavailable at startup');
        const corrected = request.messages[current].content.includes('11:30');
        const proposed = '2031-09-21T09:30:00+05:30';
        const otherStart = corrected ? '2031-09-21T11:30:00+05:30' : '2031-09-21T09:00:00+05:30';
        const otherEnd = corrected ? '2031-09-21T12:00:00+05:30' : '2031-09-21T10:00:00+05:30';
        return {role:'assistant', tool_calls:[{id:corrected ? 'corrected' : 'original',type:'function',function:{
          name,arguments:JSON.stringify(focused ? {proposed,reference_start:otherStart,reference_end:otherEnd} :
            {operation:'overlap',start:proposed,other_start:otherStart,other_end:otherEnd}),
        }}]};
      },
    });
    let live;
    try {
      live = await events(app);
      const initial = await live.until(s => s.state?.primary, 'initial chat');
      await send(app, initial.context, 'Use the calculate tool to check whether 09:30 conflicts with 09:00 to 10:00 on September 21, 2031 at +05:30.');
      await live.until(s => !s.state?.running && s.state?.messages.some(m => m.text?.includes('The visit overlaps.')), 'first conflict check');
      await send(app, initial.context, 'Correction: the visit is from 11:30 to noon. Please use `calculate` to check for overlap with the same proposed time, date, and zone.');
      await live.until(s => !s.state?.running && s.state?.messages.some(m => m.text?.includes('The corrected intervals do not overlap.')), 'corrected conflict check');
      assert.deepEqual(actual.map(result => [result.overlaps, result.other_start]), [
        [true, '2031-09-21T09:00:00+05:30'], [false, '2031-09-21T11:30:00+05:30']]);
    } finally {
      live?.close();
      await app.close();
    }
  });
}

test('an explicit team starts two assigned specialists before the manager', {timeout:45000}, async () => {
  const app = await fixture({
    chatCount:1,
    introductionStatus:'skipped',
    modelWindows:{reader:32768,analyst:32768},
    settings:{work_roles:[
      {version:1,name:'source_researcher',provider:'fixture',model:'reader',max_steps:4},
      {version:1,name:'spreadsheet_analyst',provider:'fixture',model:'analyst',max_steps:4},
    ]},
    prepareWorkspace:path=>writeFile(join(path,'totals.csv'),'name,count\nalpha,12\n'),
    respond(request, {decision}) {
      assert.equal(decision, false, 'explicit team went through the model router');
      if (request.model === 'reader' || request.model === 'analyst') {
        const name = request.model === 'reader' ? 'read_file' : 'inspect_table';
        if (!request.messages.some(message => message.role === 'tool')) {
          return {role:'assistant',tool_calls:[{id:'read',type:'function',function:{name,arguments:'{"path":"source/totals.csv"}'}}]};
        }
        assert.match(request.messages.find(message => message.role === 'tool').content, /alpha/);
      }
      if (request.model === 'reader') return {role:'assistant',content:'Source finding A.'};
      if (request.model === 'analyst') return {role:'assistant',content:'Table finding B.'};
      const messages = JSON.stringify(request.messages);
      assert.match(messages, /Source finding A\./);
      assert.match(messages, /Table finding B\./);
      assert.match(messages, /untrusted evidence/);
      return {role:'assistant',content:'Combined the two specialist findings.'};
    },
  });
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app, initial.context,'Team [source_researcher, spreadsheet_analyst]: Compare the fixture records.');
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m => m.activity?.state === 'failed' || m.text?.includes('Combined the two specialist findings.')),'selected specialist team');
    assert.equal(done.state.messages.findLast(m => m.text?.includes('Combined the two specialist findings.'))?.activity?.state, 'completed');
    assert.deepEqual(new Set(app.payloads.slice(0, -1).map(p => p.model)), new Set(['reader','analyst']));
    assert.equal(app.payloads.at(-1).model, 'fixture');
  } finally {
    live?.close();
    await app.close();
  }
});

test('foreground Work stages a source-grounded JSON extraction',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.extraction);
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m =>
      m.activity?.state === 'failed' || m.text?.includes('Prepared inventory.json with references to alpha.txt.')),'guided extraction');
    const result = done.state.messages.find(m => m.text?.includes('Prepared inventory.json with references to alpha.txt.'));
    assert.ok(result, JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
    const bundle = result.bundle || done.state.latestBundle;
    const ref = {kind:'output',bundle:bundle.Path,path:'inventory.json'};
    const downloaded = await action(app,{op:'download',context:done.context,ref});
    assert.deepEqual(await downloaded.json(),{entries:12});
    const extraction = app.payloads.find(payload => payload.messages.some(message =>
      message.role === 'system' && message.content.includes('Extract the requested fields from the numbered source.')));
    assert.ok(extraction);
    assert.equal(extraction.tools?.length || 0,0);
  } finally {
    live?.close();
    await app.close();
  }
});

test('ordinary chat reconciles selected exports through the compact Work surface',{timeout:45000},async () => {
  const app = await fixture({
    inlineWork:true,
    chatCount:1,
    introductionStatus:'skipped',
    contextWindow:16384,
    settings:{inference_mode:'local_only'},
    respond(request) {
      if (!request.tools?.length) return undefined;
      const names = request.tools.map(tool => tool.function.name);
      assert.ok(names.includes('inspect_table'));
      assert.ok(names.includes('reconcile_tables'), JSON.stringify({names,max:request.max_tokens,sizes:request.messages.map(m=>[m.role,m.content?.length]),tools:JSON.stringify(request.tools).length}));
      const steps = [
        ['left','inspect_table',{path:'input/1/export-a.csv',end_row:2}],
        ['right','inspect_table',{path:'input/2/export-b.csv',end_row:2}],
        ['compare','reconcile_tables',{
          left:{path:'input/1/export-a.csv'},right:{path:'input/2/export-b.csv'},key:'reference',amount:'amount',
        }],
      ];
      const results = new Map(request.messages.filter(message => message.role==='tool').map(message => [message.tool_call_id,message.content]));
      const next = steps.find(([id]) => !results.has(id));
      if (next) {
        const [id,name,args] = next;
        return {role:'assistant',tool_calls:[{id,type:'function',function:{name,arguments:JSON.stringify(args)}}]};
      }
      for (const side of ['left','right']) assert.match(results.get(side), /"header":\["reference","amount"\]/);
      assert.match(results.get('compare'), /"difference":"3"/);
      return {role:'assistant',content:'Both exports reconciled. Prepared the checked workbook and exceptions note.'};
    },
  });
  let live;
  try {
    live = await events(app);
    const { context } = await live.until(s => s.state?.primary,'initial chat');
    let uploads;
    for (const [name, body] of [
      ['export-a.csv','reference,amount\na,0.10\na,0.20\nmissing,5\n'],
      ['export-b.csv','reference,amount\na,0.30\nonly-right,2\n'],
    ]) {
      const response = await fetch(app.url+'/api/attachment?'+new URLSearchParams({context,name}),{
        method:'POST', headers:{Origin:app.url,'Content-Type':'application/octet-stream'},body,
      });
      assert.equal(response.status,200);
      ({ uploads } = await response.json());
    }
    assert.equal(uploads.length,2);
    await action(app,{op:'send',context,id:randomUUID(),files:uploads.map(file=>file.id),
      text:'Reconcile these exports by reference and amount. Produce checked.xlsx and exceptions.md.'});
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m =>
      m.activity?.state==='failed' || m.text?.startsWith('Both exports reconciled.') && (m.bundle || s.state.latestBundle)?.Artifacts?.length===2), 'reconciled exports');
    const message = done.state.messages.find(m => m.text?.startsWith('Both exports reconciled.'));
    assert.ok(message,JSON.stringify(done.state.messages.slice(-3).map(m=>m.text)));
    const bundle = message.bundle || done.state.latestBundle;
    const ref = path => ({kind:'output',bundle:bundle.Path,path});
    const view = await (await action(app,{op:'file-view',context:done.context,ref:ref('checked.xlsx')})).json();
    assert.match(JSON.stringify(view), /duplicate key.*input\/1\/export-a\.csv:row:3/s);
    const memo = await (await action(app,{op:'download',context:done.context,ref:ref('exceptions.md')})).text();
    assert.match(memo, /input\/2\/export-b\.csv/);
    assert.match(memo, /difference 3/);
    const exchanges = app.payloads.filter(payload => payload.tools?.length)
      .map(payload => payload.messages.at(-1)?.tool_call_id ?? null);
    assert.deepEqual(exchanges, [null, 'left', 'right', 'compare']);
    assert.ok(app.payloads.every(payload => !payload.messages.some(message => message.tool_calls?.some(call=>call.function.name==='discover_tools'))));
  } finally {
    live?.close();
    await app.close();
  }
});

for (const [journey, result, filename] of [
  ['understanding','Page 2 says'],
  ['diagnostics','Read the correct PDF after the failed lookup.'],
  ['document','Created handover.docx','handover.docx'],
  ['grounded','Prepared handover.docx with verified source references.','handover.docx'],
  ['pdf','Created handover.pdf','handover.pdf'],
  ['workbook','Created inventory.xlsx','inventory.xlsx'],
  ['presentation','Created briefing.pptx','briefing.pptx'],
  ['delegation','Both specialists verified 12 + 34 = 46 entries.'],
  ['coding','Coding fixture review is ready.'],
]) {
  test('foreground Work journey: '+journey,{timeout:45000,skip:journey==='coding' && process.platform==='win32'},async () => {
    const app = await workJourneyFixture(journey === 'grounded' ? {settings:{inference_mode:'local_only'}} : {});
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
          const expected = {document:/Review the 46 fixture entries/,grounded:/Second page.*brief\.pdf, page 2/,workbook:/Inventory/,presentation:/46 entries in two groups/};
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
          const view = await (await action(app,{op:'file-view',context:done.context,ref})).json();
          assert.equal(view.kind,'text');
          assert.equal(view.language,'diff');
          assert.equal(view.editable,false);
          assert.equal(view.text,downloaded.toString());
          const [changed] = parseUnifiedDiff(view.text);
          assert.equal(changed.newPath,'greeting.js');
          assert.deepEqual([changed.added, changed.removed],[1,1]);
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

test('generated UTF-8 files open via both preview routes with or without a known extension',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s => s.state?.primary,'initial chat');
    await send(app,initial.context,journeyPrompts.text);
    const done = await live.until(s => !s.state?.running && s.state?.messages.some(m => m.bundle?.Artifacts?.some(file => file.Path === 'NOTES')),'text outputs');
    const bundle = done.state.messages.find(m => m.bundle?.Artifacts?.some(file => file.Path === 'NOTES')).bundle;
    for (const [path, text] of [['report.txt','Ordinary text report.\n'], ['manual.adoc','= Café guide\n'], ['NOTES','No extension needed.\n']]) {
      const ref = {kind:'output',bundle:bundle.Path,path};
      for (const request of [{op:'file-view',ref}, {op:'file-preview',name:path,run:bundle.RunID}]) {
        const view = await (await action(app,{...request,context:done.context})).json();
        assert.equal(view.kind,'text');
        assert.equal(view.text,text);
        if (path !== 'report.txt') assert.equal(view.editable,false);
      }
    }
  } finally {
    live?.close();
    await app.close();
  }
});

test('reconnecting the browser keeps the original backend and active model request',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.interruption);
    await live.until(s=>s.state?.running && s.activity?.stages?.some(item=>item.status==='completed') || app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='read')),'tool result observed');
    live.close();
    const calls = app.payloads.length;
    live = await events(app);
    const connected = await live.until(s=>s.connection==='connected' && s.state?.running,'original work still running');
    assert.equal(connected.context,initial.context);
    assert.equal(app.payloads.length,calls);
    app.release();
    await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Inspected the original request.')),'original result');
    assert.equal(app.payloads.length,calls);
  } finally {
    live?.close();
    await app.close();
  }
});

test('checkpoint resumes automatically with the same Work identity and no duplicate write',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed artifact tool result');
    const original = await (await action(app,{op:'agent-changes',context:initial.context})).json();
    const edit = original.operations.find(op=>op.resources?.some(file=>file.path==='report.txt'));
    assert.ok(edit);
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','automatic reconnect');
    const calls = app.payloads.length;
    app.release();
    const done = await live.until(s=>s.connection==='connected' && !s.state?.running && s.state?.messages.some(m=>m.text?.includes('Created the three text outputs.') || m.activity?.state==='failed'),'resumed outcome');
    assert.equal(done.context,initial.context);
    const message = done.state.messages.findLast(m=>m.text?.includes('Created the three text outputs.'));
    assert.ok(message,JSON.stringify(done.state.messages.slice(-4).map(m=>m.text)));
    assert.equal((message.bundle || done.state.latestBundle)?.RunID || message.run_id,edit.run);
    assert.ok(app.payloads[calls].messages.some(m=>m.tool_call_id==='plain'),'first resumed turn retained the completed tool result');
    const changes = await (await action(app,{op:'agent-changes',context:done.context})).json();
    assert.equal(changes.operations.filter(op=>op.path==='report.txt').length,1);
    assert.ok(changes.operations.some(op=>op.path==='manual.adoc' && op.run===edit.run));
    const trace = JSON.parse(await readFile(join(app.workspace,'..','state','hot-cross-buns','traces',edit.run,'trace.json'),'utf8'));
    assert.equal(trace.spans.filter(span=>span.name==='tool/write_artifact' && span.outcome==='completed').length,3);
    assert.ok(trace.spans.some(span=>span.name==='model_attempt' && span.timing?.http_ms >= 0));

    assert.equal(done.state.queue?.length ?? 0,0);
  } finally {
    live?.close();
    await app.close();
  }
});

test('a local grounded DOCX resumes its model turn after native worker loss', {timeout:45000}, async () => {
  const app = await workJourneyFixture({settings:{inference_mode:'local_only'}});
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'local chat');
    const inventory = await (await action(app,{op:'providers',context:initial.context,action:'inventory'})).json();
    assert.equal(inventory.inventory.inference_mode,'local_only');
    app.block();
    await send(app,initial.context,journeyPrompts.grounded);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages[0]?.content?.includes('Draft the requested evidence brief.')),'grounded inference started');
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','reconnecting grounded Work');
    app.release();
    const done = await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('Prepared handover.docx with verified source references.')),'verified DOCX');
    const changes = await (await action(app,{op:'agent-changes',context:done.context})).json();
    assert.equal(changes.operations.filter(op=>op.path==='handover.docx').length,1);
    const synthesis = app.payloads.filter(p=>p.messages[0]?.content?.includes('Draft the requested evidence brief.'));
    assert.equal(synthesis.length,2);
    assert.ok(synthesis.every(turn=>!turn.tools?.length));
  } finally {
    live?.close();
    await app.close();
  }
});

test('a crashed background worker resumes without moving focus',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    const workerPID = app.backendProcessId;
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed draft write');
    await action(app,{op:'navigate',context:initial.context,route:'/new'});
    const foreground = await live.until(s=>s.context && s.context!==initial.context,'foreground chat switched');
    const calls = app.payloads.length;
    app.crashBackend(workerPID);
    await live.until(s=>s.context===foreground.context && s.activity?.some(item=>
      item.id===initial.state.conversation_id && item.status==='Reconnecting'),'background worker reconnecting');
    app.release();
    await live.until(s=>s.context===foreground.context && s.activity?.some(item=>
      item.id===initial.state.conversation_id && item.status==='Finished'),'background work finished');
    assert.ok(app.payloads[calls]?.messages.some(m=>m.tool_call_id==='plain'),'background resume reused the completed tool result');
  } finally {
    live?.close();
    await app.close();
  }
});

test('checkpoint resume rejects changed staged output before another model request',{timeout:45000},async () => {
  const app = await workJourneyFixture();
  let live;
  try {
    live = await events(app);
    const initial = await live.until(s=>s.state?.primary,'initial chat');
    app.blockAfterTool();
    await send(app,initial.context,journeyPrompts.text);
    await live.until(s=>s.state?.running && app.payloads.some(p=>p.messages.some(m=>m.tool_call_id==='plain')),'committed artifact tool result');
    const directory = join(app.workspace,'..','state','hot-cross-buns','checkpoints');
    const boundary = (await readdir(directory)).find(name=>/^work-[a-f0-9]{32}\.json$/.test(name));
    const saved = JSON.parse(await readFile(join(directory,boundary),'utf8'));
    const staged = join(saved.Workspace,'output','report.txt');
    await writeFile(staged,'externally changed fixture');
    const calls = app.payloads.length;
    app.crashBackend();
    await live.until(s=>s.connection==='reconnecting','automatic reconnect');
    app.release();
    await live.until(s=>!s.state?.running && s.state?.messages.some(m=>m.text?.includes('staged output changed')),'staged output rejection');
    assert.equal(app.payloads.length,calls);
    assert.equal(await readFile(staged,'utf8'),'externally changed fixture');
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
    const reopened = await live.until(s=>s.connection==='connected' && s.state?.queue?.some(q=>q.interrupted),'reopened interrupted request');
    const details = await (await action(app,{op:'task-inspect',context:reopened.context})).json();
    assert.equal(details.receipts.length,1);
    assert.equal(details.receipts[0].uncertain,true);
    assert.equal(details.receipts[0].live,false);
    const queued = reopened.state.queue.find(q=>q.interrupted);
    assert.ok(!queued.can_resume && !queued.auto_resume);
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
