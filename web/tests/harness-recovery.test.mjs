import assert from 'node:assert/strict';
import test from 'node:test';
import { randomUUID } from 'node:crypto';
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
