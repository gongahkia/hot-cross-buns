import assert from 'node:assert/strict';
import test from 'node:test';
import { randomUUID } from 'node:crypto';
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fixture } from './fixture.mjs';

async function events(app) {
 const abort=new AbortController(),response=await fetch(app.url+'/api/events',{signal:abort.signal});
 const reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
 return {close:()=>abort.abort(),async until(predicate){
  const timeout=setTimeout(()=>abort.abort(),20000);
  try {for(;;){const end=buffer.indexOf('\n\n');if(end>=0){const value=JSON.parse(buffer.slice(6,end));buffer=buffer.slice(end+2);if(!value.switching&&predicate(value))return value;}else{const part=await reader.read();if(part.done)throw Error('Event stream ended');buffer+=part.value;}}}finally{clearTimeout(timeout);}
 }};
}

for(const faults of [[503,503],[401],[503,503,503]])test(`real browser gateway and Go harness handle provider failures ${faults}`,{timeout:45000},async()=>{
 const app=await fixture({inlineWork:true,chatCount:1,introductionStatus:'skipped',providerFaults:faults});let live;
 try{
  live=await events(app);const initial=await live.until(s=>s.state?.primary);
  const response=await fetch(app.url+'/api/action',{method:'POST',headers:{'Content-Type':'application/json',Origin:app.url},body:JSON.stringify({op:'send',context:initial.context,id:randomUUID(),text:'Run fixture activity. Read the note and summarize it.',files:[]})});
  assert.equal(response.status,200);
  const success=faults.length===2;
  const final=await live.until(s=>!s.state?.running&&s.state?.messages?.some(m=>m.activity?.state===(success?'completed':'failed')));
  const workerCalls=app.payloads.filter(p=>p.tools?.length);
  if(success){
   assert.ok(final.state.messages.some(m=>m.text?.includes('Fixture answer')));
   // two failed turns, successful tool selection, then one successful answer.
   assert.equal(workerCalls.length,4);
   assert.equal(workerCalls.filter(p=>p.messages.some(m=>m.role==='tool')).length,1,'failed turns must not invent tool receipts');
   live.close();await app.restart();live=await events(app);
   const resumed=await live.until(s=>s.state?.primary);
   assert.ok(resumed.state.messages.some(m=>m.text?.includes('Fixture answer')),'answer must survive gateway restart');
   assert.equal(app.payloads.filter(p=>p.tools?.length).length,4,'restart must not replay work');
  }else{
   assert.equal(workerCalls.length,faults.length,'permanent errors and exhausted retries must terminate');
   assert.ok(!workerCalls.some(p=>p.messages.some(m=>m.role==='tool')),'failed provider turns must not dispatch tools');
  }
 }finally{live?.close();await app.close();}
});

test('an inline chat turn shows once after the backend restarts',{timeout:45000},async()=>{
 const app=await fixture({inlineWork:true,chatCount:1,introductionStatus:'skipped'});let live;
 const text='Run fixture activity. Read the note and summarize it.';
 try{
  live=await events(app);const initial=await live.until(s=>s.state?.primary);
  const sent=await fetch(app.url+'/api/action',{method:'POST',headers:{'Content-Type':'application/json',Origin:app.url},body:JSON.stringify({op:'send',context:initial.context,id:randomUUID(),text,files:[]})});
  assert.equal(sent.status,200);
  await live.until(s=>!s.state?.running&&s.state?.messages?.some(m=>m.text?.includes('Fixture answer')));
  live.close();await app.restart();live=await events(app);
  const resumed=await live.until(s=>s.state?.primary&&s.state?.messages?.some(m=>m.text?.includes('Fixture answer')));
  const shown=[...resumed.state.messages.map(m=>m.text),...(resumed.state.dialogue||[]).flatMap(d=>[d.text,d.response])];
  assert.equal(shown.filter(value=>value===text).length,1,'the prompt must appear once: '+JSON.stringify(resumed.state.dialogue));
  assert.ok(!shown.includes('Handling this here.'),'the admission note is not a reply');
 }finally{live?.close();await app.close();}
});

for (const scenario of [
 {name:'plain chat recovers after unavailable and a dropped connection', contextWindow:8192, faults:[503,'disconnect'], decisions:['scheduled','scheduled'], calls:3, state:'answered'},
 {name:'structured chat recovers on the same provider', contextWindow:65536, faults:[503], decisions:['scheduled'], calls:2, state:'answered'},
 {name:'chat respects a retry hint outside its budget', contextWindow:8192, faults:[{status:503,retryAfter:'120'}], decisions:['delay_limit'], calls:1, state:'failed'},
 {name:'chat leaves rejected credentials for the user', contextWindow:8192, faults:[401], decisions:[], calls:1, state:'failed'},
 {name:'chat keeps the prompt after three unavailable responses', contextWindow:8192, faults:[503,503,503], decisions:['scheduled','scheduled','exhausted'], calls:3, state:'failed'},
]) test(scenario.name,{timeout:35000},async()=>{
 const text='How should I organize my afternoon?';
 const app=await fixture({contextWindow:scenario.contextWindow,introductionStatus:'skipped',chatCount:1,
  settings:{inference_mode:'local_only'},conversationalReplies:true,conversationFaults:scenario.faults});
 let live;
 try {
  live=await events(app);const initial=await live.until(s=>s.state?.primary);
  const sent=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},
   body:JSON.stringify({op:'send',context:initial.context,id:randomUUID(),text,files:[]})});
  assert.equal(sent.status,200);
  const final=await live.until(s=>s.state?.dialogue?.some(turn=>turn.text===text&&['answered','failed'].includes(turn.state)));
  assert.ok(final.state.dialogue.some(turn=>turn.text===text),'the original prompt survives');
  assert.equal(app.payloads.length,scenario.calls);
  assert.ok(app.payloads.every(p=>!p.tools?.length&&!p.messages.some(m=>m.role==='tool')));
  const directories=await readdir(app.traceDirectory);
  const traces=await Promise.all(directories.map(async name=>JSON.parse(await readFile(join(app.traceDirectory,name,'trace.json'),'utf8'))));
  const route=traces.find(trace=>trace.spans.some(span=>span.name==='routing'));
  assert.ok(route);
  const turn=final.state.dialogue.find(item=>item.text===text);
  assert.equal(turn.state,scenario.state,JSON.stringify(route.spans.filter(span=>span.name==='model_attempt'||span.name==='provider_retry')));
  const retries=route.spans.filter(span=>span.name==='provider_retry').map(span=>span.retry);
  assert.deepEqual(retries.map(retry=>retry.decision),scenario.decisions);
  if (scenario.faults.includes('disconnect')) {
   assert.equal(retries[0].http_status,503);
   assert.equal(retries[1].reason,'connection_interrupted');
  }
  assert.ok(!JSON.stringify(route).includes(text));
 }finally{live?.close();await app.close();}
});
