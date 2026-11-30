import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { randomUUID } from 'node:crypto';
import test from 'node:test';
import {fixture} from './fixture.mjs';

test('browser imports an exact /v3 loopback catalog and uses it in Local Only mode', {timeout:30000}, async () => {
  const calls = [];
  let chatRequest;
  const local = createServer(async (req, res) => {
    calls.push({method:req.method, path:req.url, authorization:req.headers.authorization});
    if (req.url === '/v3/models') {
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({data:[{id:'test-reader'},{id:'test-reader'}]}));
    } else if (req.url === '/v3/chat/completions') {
      const chunks = [];
      for await (const chunk of req) chunks.push(chunk);
      chatRequest = JSON.parse(Buffer.concat(chunks).toString());
      const content = JSON.stringify({kind:'reply',text:'The imported model answered.'});
      res.setHeader('Content-Type', 'application/json');
      res.end(JSON.stringify({choices:[{message:{role:'assistant',content},finish_reason:'stop'}]}));
    } else {
      res.writeHead(404).end();
    }
  });
  await new Promise(resolve => local.listen(0, '127.0.0.1', resolve));
  const app = await fixture({chatCount:1, introductionStatus:'skipped', settings:{inference_mode:'local_only'}});
  const abort = new AbortController();
  try {
    const stream = await fetch(app.url + '/api/events', {signal:abort.signal});
    const reader = stream.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    const next = async predicate => {
      for (;;) {
        const end = buffer.indexOf('\n\n');
        if (end === -1) {
          const chunk = await reader.read();
          if (chunk.done) throw Error('Browser event stream ended');
          buffer += chunk.value;
          continue;
        }
        const state = JSON.parse(buffer.slice(6, end));
        buffer = buffer.slice(end + 2);
        if (predicate(state)) return state;
      }
    };
    const initial = await next(value => value.state?.composer?.id);
    assert.equal((await fetch(app.url + '/local-endpoint.mjs')).status, 200);
    const action = async body => {
      const r = await fetch(app.url + '/api/action', {method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify({op:'providers',context:initial.context,...body})});
      return {status:r.status, value:await r.json()};
    };
    const provider = 'local-test';
    assert.equal((await action({action:'endpoint_review', provider, endpoint:'http://192.0.2.1:8080/v1'})).status, 409);
    const review = await action({action:'endpoint_review', provider, endpoint:'http://localhost:' + local.address().port + '/v3', structuredOutput:true});
    assert.equal(review.status, 200, JSON.stringify(review.value));
    assert.deepEqual(review.value.review.models, ['test-reader']);
    assert.equal(review.value.review.options.native_structured, 'true');
    assert.deepEqual(calls, [{method:'GET',path:'/v3/models',authorization:undefined}]);
    const reviewId = review.value.review.id;
    assert.equal((await action({action:'endpoint_save', reviewId})).value.confirmed, true);
    assert.equal((await action({action:'endpoint_save', reviewId})).status, 409);
    const current = await next(value => value.state?.composer?.models?.some(model => model.provider === provider));
    assert.equal(current.state.provider, initial.state.provider);
    assert.ok(current.state.composer.models.some(model => model.provider === provider && model.processing === 'local_endpoint'));
    const role = await action({action:'specialist_review', role:'source_researcher', provider, model:'test-reader', max_steps:5, inherit:false});
    assert.equal(role.status, 200, JSON.stringify(role.value));
    assert.equal((await action({action:'specialist_save', reviewId:role.value.review.id})).value.confirmed, true);
    const chosen = await action({op:'frame',frame:{type:'composer',composer:{id:current.state.composer.id,request_id:randomUUID(),action:'model',provider,model:'test-reader'}}});
    assert.equal(chosen.status,200,JSON.stringify(chosen.value));
    await next(value => value.state?.provider === provider && value.state.model === 'test-reader');
    assert.equal(calls.length, 1);
    const sent = await action({op:'send',id:randomUUID(),text:'How are things today?',files:[]});
    assert.equal(sent.status, 200, JSON.stringify(sent.value));
    await next(value => value.state?.dialogue?.some(turn => turn.response === 'The imported model answered.'));
    assert.equal(chatRequest.model, 'test-reader');
    assert.equal(chatRequest.response_format.type, 'json_schema');
    assert.equal(chatRequest.response_format.json_schema.name, 'hcb_conversation_decision');
    assert.deepEqual(chatRequest.response_format.json_schema.schema.required, ['kind', 'text']);
  } finally {
    abort.abort();
    await app.close();
    await new Promise(resolve => local.close(resolve));
  }
});

test('model inventory is a separate read-only operation and preserves the conversation draft',{timeout:30000},async()=>{
  const app=await fixture();const abort=new AbortController();
  try {
    const response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
    while(!buffer.includes('\n\n')){const part=await reader.read();if(part.done)throw Error('Missing state');buffer+=part.value;}
    const state=JSON.parse(buffer.slice(6,buffer.indexOf('\n\n'))),context=state.context;
    const action=async body=>{const result=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify(body)});return {status:result.status,value:await result.json()}};
    await action({op:'save',context,text:'Keep my model research note'});
    const inventory=await action({op:'providers',action:'inventory',context});assert.equal(inventory.status,200);assert.equal(inventory.value.inventory.agents.length,7);assert.equal(app.payloads.length,0);
    const openRouter = inventory.value.inventory.providers.find(provider => provider.id === 'openrouter');
    assert.ok(openRouter.models.includes('thinkingmachines/inkling-2-mini'));
    assert.ok(openRouter.models.includes('thinkingmachines/inkling-2-small'));
    const fireworks = inventory.value.inventory.providers.find(provider => provider.id === 'fireworks');
    assert.ok(fireworks.models.includes('accounts/fireworks/models/inkling-2-small'));
    assert.equal((await action({op:'draft',context})).value.text,'Keep my model research note');
    assert.equal((await action({op:'providers',action:'inventory',context:'conversation:another'})).status,409);
    assert.equal((await fetch(app.url+'/models-view.mjs')).status,200);
  }finally{abort.abort();await app.close()}
});

test('Local Only changes require an explicit browser action and preserve the draft', {timeout:30000}, async () => {
  const app = await fixture({settings:{inference_mode:'local_only'}});
  const abort = new AbortController();
  try {
    const response = await fetch(app.url+'/api/events',{signal:abort.signal});
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = '';
    while (!buffer.includes('\n\n')) {
      const part = await reader.read();
      assert.equal(part.done,false);
      buffer += part.value;
    }
    const {context} = JSON.parse(buffer.slice(6,buffer.indexOf('\n\n')));
    const call = async body => {
      const response = await fetch(app.url+'/api/action',{
        method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},
        body:JSON.stringify({context,...body}),
      });
      assert.equal(response.status,200);
      return response.json();
    };
    const mode = async () => (await call({op:'providers',action:'inventory'})).inventory.inference_mode;
    assert.equal(await mode(),'local_only');
    await call({op:'save',text:'An unsent local note'});
    assert.equal((await call({op:'providers',action:'inference_mode',mode:'allow_cloud'})).confirmed,true);
    assert.equal(await mode(),'allow_cloud');
    await call({op:'providers',action:'inference_mode',mode:'local_only'});
    assert.equal(await mode(),'local_only');
    assert.equal((await call({op:'draft'})).text,'An unsent local note');
    assert.equal(app.payloads.length,0);
  } finally {
    abort.abort();
    await app.close();
  }
});

test('specialist model assignment traverses the native bridge with an exact single-use review',{timeout:30000},async()=>{
 const app=await fixture();const abort=new AbortController();
 try {
  const response=await fetch(app.url+'/api/events',{signal:abort.signal}),reader=response.body.pipeThrough(new TextDecoderStream()).getReader();let buffer='';
  while(!buffer.includes('\n\n'))buffer+=(await reader.read()).value;
  const {context}=JSON.parse(buffer.slice(6,buffer.indexOf('\n\n')));
  const action=async body=>{const r=await fetch(app.url+'/api/action',{method:'POST',headers:{Origin:app.url,'Content-Type':'application/json'},body:JSON.stringify({op:'providers',context,...body})});return {status:r.status,value:await r.json()}};
  const review=await action({action:'specialist_review',role:'source_researcher',provider:'fixture',model:'fixture',max_steps:5,inherit:false});assert.equal(review.status,200,JSON.stringify(review.value));assert.equal(review.value.review.role,'source_researcher');
  const before=await action({action:'inventory'});assert.equal(before.value.inventory.agents.find(a=>a.name==='source_researcher').inherits,true);
  const saved=await action({action:'specialist_save',reviewId:review.value.review.id});assert.equal(saved.status,200,JSON.stringify(saved.value));assert.equal(saved.value.confirmed,true);
  const after=await action({action:'inventory'});const role=after.value.inventory.agents.find(a=>a.name==='source_researcher');assert.equal(role.provider,'fixture');assert.equal(role.model,'fixture');assert.equal(role.max_steps,5);assert.equal(role.inherits,false);
  assert.equal((await action({action:'specialist_save',reviewId:review.value.review.id})).status,409);assert.equal(app.payloads.length,0);
 }finally{abort.abort();await app.close()}
});
