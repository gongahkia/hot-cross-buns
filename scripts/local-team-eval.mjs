import { randomInt, randomUUID } from 'node:crypto';
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fixture } from '../web/tests/fixture.mjs';

const args = process.argv.slice(2);
const controlled = args.at(-1) === '--scripted-manager';
if (controlled) args.pop();
const [sourceEndpoint, sourceModel, tableEndpoint, tableModel] = args;
if (args.length !== 4 || args.some(arg => !arg)) {
  throw Error('Usage: node scripts/local-team-eval.mjs READER_URL READER_MODEL TABLE_URL TABLE_MODEL [--scripted-manager]');
}
const timeout = Number(process.env.HCB_TEAM_EVAL_MS || 240000);
if (!Number.isInteger(timeout) || timeout < 10000 || timeout > 900000) throw Error('Set HCB_TEAM_EVAL_MS to 10000–900000.');
const code = 'ORCHID-' + randomInt(10000, 99999), quantity = randomInt(170, 499);
const quantityPattern = new RegExp('\\b' + quantity + '\\b');
const correctRow = text => text?.includes(code) && quantityPattern.test(text) && text.includes('stock.csv');
const prompt = 'Team [source_researcher, spreadsheet_analyst]: Read the second data row of source/stock.csv (the third CSV line after counting the header). Use your file or table tool and report the exact stock code, quantity and source path.';
let fixtureRequests = 0;
const app = await fixture({
  chatCount: 1, introductionStatus: 'skipped',
  settings: { search: {provider:'off'} },
  prepareWorkspace: path => writeFile(join(path, 'stock.csv'), 'stock_code,quantity\nTULIP-341,51\n' + code + ',' + quantity + '\n'),
  respond(payload) {
    fixtureRequests++;
    if (!controlled) return {role:'assistant',content:'The trial unexpectedly reached the scripted provider.'};
    const findings = payload.messages.find(message => message.content.includes('Team results: '))?.content;
    const complete = findings && JSON.parse(findings.split('Team results: ')[1]).filter(result =>
      result.Status === 'completed' && correctRow(result.Summary)).length === 2;
    return {role:'assistant',content:complete ? 'Both specialists reported ' + code + ' and ' + quantity + ' from stock.csv.' : 'The specialists did not independently verify the target row.'};
  },
});
const abort = new AbortController();
const report = { scripted_manager: controlled, models: [sourceModel, tableModel], expected: {code, quantity}, passed: false };
let latest, timer;
try {
  timer = setTimeout(() => abort.abort(), timeout);
  const response = await fetch(app.url + '/api/events', {signal:abort.signal});
  if (!response.ok) throw Error('Browser event stream failed.');
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = '';
  const wait = async predicate => {
    while (!latest || !predicate(latest)) {
      const end = buffer.indexOf('\n\n');
      if (end < 0) {
        const chunk = await reader.read();
        if (chunk.done) throw Error('Browser event stream ended.');
        buffer += chunk.value;
        continue;
      }
      latest = JSON.parse(buffer.slice(6, end));
      buffer = buffer.slice(end + 2);
    }
    return latest;
  };
  const current = await wait(value => value.state?.primary && value.state?.composer?.id);
  const action = async body => {
    const res = await fetch(app.url + '/api/action', {
      method:'POST', headers:{Origin:app.url,'Content-Type':'application/json'},
      body:JSON.stringify({context:current.context, ...body}), signal:abort.signal,
    });
    const result = await res.json();
    if (!res.ok) throw Error(result.error || 'Browser action returned HTTP ' + res.status);
    return result;
  };
  const setup = async (role, provider, endpoint, model) => {
    const {review} = await action({op:'providers',action:'endpoint_review',provider,endpoint});
    if (!review?.models?.includes(model)) throw Error('The local catalog did not list ' + model);
    await action({op:'providers',action:'endpoint_save',reviewId:review.id});
    const assignment = await action({op:'providers',action:'specialist_review',role,provider,model,max_steps:5,inherit:false});
    await action({op:'providers',action:'specialist_save',reviewId:assignment.review.id});
  };
  await setup('source_researcher','eval-reader',sourceEndpoint,sourceModel);
  await setup('spreadsheet_analyst','eval-table',tableEndpoint,tableModel);
  if (!controlled) {
    const choices = await wait(value => ['eval-reader','eval-table'].every(provider =>
      value.state?.composer?.models?.some(model => model.provider === provider)));
    await action({op:'frame',frame:{type:'composer',composer:{id:choices.state.composer.id,request_id:randomUUID(),action:'model',provider:'eval-reader',model:sourceModel}}});
    await wait(value => value.state?.provider === 'eval-reader');
  }
  const started = performance.now();
  await action({op:'send',id:randomUUID(),text:prompt,files:[]});
  const done = await wait(value => !value.state?.running && !value.state?.working && value.state?.messages?.some(message => message.activity?.finished_at));
  report.milliseconds = Math.round(performance.now() - started);
  const answer = done.state.messages.findLast(message => message.activity?.finished_at);
  report.answer = answer?.text || '';
  report.terminal_state = answer?.activity?.state;
  report.tools = (answer?.activity?.entries || []).filter(entry => entry.kind === 'tool').map(entry => ({name:entry.tool,state:entry.state}));
  report.specialists = (done.agents || []).map(({title,model,state,output,error}) => ({role:title,model,state,output,error}));
  report.scripted_requests = fixtureRequests;
  report.passed = report.terminal_state === 'completed' && correctRow(report.answer) && report.specialists.length === 2 &&
    report.specialists.every(worker => worker.state === 'completed' && correctRow(worker.output)) &&
    report.tools.some(tool => tool.state === 'completed' && ['read_file','inspect_table','extract_document'].includes(tool.name)) &&
    (controlled || fixtureRequests === 0);
} catch (error) {
  report.error = error.name === 'AbortError' ? 'Trial reached its wall time limit.' : error.message;
  report.last_status = latest?.state?.status;
  report.specialists = (latest?.agents || []).map(({title,model,state,output,error}) => ({role:title,model,state,output,error}));
} finally {
  clearTimeout(timer);
  abort.abort();
  await app.close();
}
console.log(JSON.stringify(report, null, 2));
if (!report.passed) process.exitCode = 1;
