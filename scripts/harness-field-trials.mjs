import { cp, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { fixture } from '../web/tests/fixture.mjs';

const corpus = new URL('../internal/eval/testdata/user-work-v4/', import.meta.url);
const cases = JSON.parse(await readFile(new URL('dataset.json', corpus), 'utf8')).cases;
const scenario = cases.find(value => value.id === process.argv[2]);
const longSource = process.argv[2] === 'long-source';
if (!scenario && !longSource) throw new Error('Choose a User Work case ID or long-source.');
const [, , , ...options] = process.argv;
const contextWindow = Number(options[0]?.startsWith('--') ? 131072 : options.shift() ?? 131072);
const omitted = options[0] === '--omit' ? options[1] : undefined;
if (options.length && (options.length !== 2 || !omitted || !scenario?.contract.artifacts.some(file => file.path === omitted))) {
  throw new Error('Use --omit followed by a deliverable in the selected case.');
}
if (!Number.isSafeInteger(contextWindow) || contextWindow < 8192) throw new Error('Enter a context window of at least 8192 tokens.');

const prompt = scenario?.objective ?? 'Read the complete rollout log in rollout-log.txt and report the final unique ticket count. Cite the record at the end and explain how the count was reconciled.';
const tools = new Set(longSource ? ['read_file', 'read_evidence'] : scenario.script.flatMap(turn => turn.tool_calls?.map(call => call.name) ?? []));
const marker = 'Final reconciliation: 118 imported, 6 duplicates, 112 unique tickets.';
const answer = content => ({ role: 'assistant', content });
const invoke = (id, name, args) => ({
  role: 'assistant',
  tool_calls: [{ id, type: 'function', function: { name, arguments: JSON.stringify(args) } }],
});

const app = await fixture({
  inlineWork: true,
  chatCount: 1,
  introductionStatus: 'skipped',
  contextWindow,
  async prepareWorkspace(workspace) {
    if (scenario) {
      await cp(fileURLToPath(new URL(scenario.source, corpus)), workspace, { recursive: true });
    } else {
      const rows = Array.from({ length: 160 }, (_, i) =>
        `Check ${i + 1}: Import in progress. Provisional counts omitted until deduplication. Operators recorded normal service, all checks logged, pending final reconciliation.`);
      await writeFile(join(workspace, 'rollout-log.txt'), [...rows, marker, ''].join('\n'));
    }
  },
  respond(request, { classification, system }) {
    if (classification && scenario) {
      const topLevel = scenario.contract.artifacts.find(file => !file.path.includes('/'));
      if (topLevel) return answer(JSON.stringify({ mode: 'draft', artifact: topLevel.path }));
    }
    if (longSource && system.includes('You compact older context for a task continuation')) {
      return answer('The provisional rollout entries contained no final count. Continue following the look-up offsets in the most recent retained page.');
    }
    if (!request.tools?.length) return undefined;
    const available = new Set(request.tools.map(tool => tool.function.name));
    const results = new Map(request.messages.filter(message => message.role === 'tool').map(message => [message.tool_call_id, message.content]));
    function next(id, name, args) {
      if (available.has(name)) return invoke(id, name, args);
      if (available.has('discover_tools') && !results.has('discover-' + id)) return invoke('discover-' + id, 'discover_tools', { query: name });
      return answer('The harness did not expose the required ' + name + ' tool.');
    }
    if (longSource) {
      const pages = [...results].filter(([id]) => id === 'read' || id.startsWith('page-'));
      if (pages.length === 0) return next('read', 'read_file', { path: 'source/rollout-log.txt' });
      const text = pages.at(-1)[1];
      if (text.includes(marker)) return answer('112 unique tickets. The final record in rollout-log.txt reconciles 118 imported tickets minus 6 duplicates.');
      let page;
      try { page = JSON.parse(text); } catch {}
      if (!page?.evidence?.id || !page.truncated || !page.next_offset_bytes) return answer('The last retained page did not contain the reconciliation record.');
      return next('page-' + page.next_offset_bytes, 'read_evidence', {id: page.evidence.id, offset_bytes: page.next_offset_bytes});
    }
    for (const step of scenario.script) {
      for (const call of step.tool_calls ?? []) {
        if (omitted && call.arguments.path === omitted && call.name.startsWith('write_')) continue;
        if (!results.has(call.id)) return next(call.id, call.name, call.arguments);
        let result;
        try { result = JSON.parse(results.get(call.id)); } catch {}
        if (result?.error || result?.ok === false) return answer('The ' + call.name + ' tool failed during this trial.');
      }
      if (step.text) return answer(step.text);
    }
  },
});
console.log(JSON.stringify({url:app.url, prompt, workspace:app.workspace, contextWindow, expectedTools:[...tools], omitted}));
for (const signal of ['SIGTERM', 'SIGINT']) process.once(signal, async () => {
  await app.close();
  process.exit(0);
});
