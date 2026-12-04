import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
const {window}=new JSDOM('');globalThis.document=window.document;globalThis.window=window;
const result = await build({
 stdin: { contents: 'export {settingsView} from "./public/views.mjs";export {inlineApproval} from "./public/reviews.mjs";export {composerProgress} from "./public/task-inspector.mjs"', resolveDir: fileURLToPath(new URL('..', import.meta.url)) },
 bundle: true, write: false, platform: 'browser', format: 'esm',
 plugins: [{ name: 'local-assets', setup(builder) {
  builder.onResolve({ filter: /^\/bakery\.json$/ }, () => ({ path: fileURLToPath(new URL('../../internal/branding/bakery.json', import.meta.url)) }));
  builder.onResolve({ filter: /^\/vendor\/(render-deps|icons-entry)\.mjs$/ }, args => ({ path: fileURLToPath(new URL('..' + args.path.replace('/vendor', ''), import.meta.url)) }));
 } }],
});
const {settingsView,inlineApproval,composerProgress}=await import('data:text/javascript;base64,'+Buffer.from(result.outputFiles[0].contents).toString('base64'));
test('Permissions opens management',()=>{
 const destinations=[];const view=settingsView({navigate:route=>destinations.push(route),backend:route=>destinations.push(route)});
 [...view.querySelectorAll('button')].find(button=>button.textContent.startsWith('Permissions')).click();assert.deepEqual(destinations,['/permissions']);
});

test('filesystem choices stay inline when activity and exact request details are collapsed', () => {
 const decisions = [], approval = inlineApproval({ choose: (review, owner, approved, choice) => decisions.push([review.id, owner, approved, choice]) });
 const progress = composerProgress({ approval: approval.element });
 document.body.replaceChildren(progress.element);
 const review = { id: 'file-review', permission: true, result: {
  title: 'Allow filesystem access', summary: 'request_access: /workspace/notes',
  fields: [{ label: 'Folder', value: '/workspace/notes' }, { label: 'Access', value: 'write' }],
  lines: ['Edit notes.md'], preview: { folder: '/workspace/notes', access: 'write' },
 } };
 const options = { context: 'file-chat' };
 approval.update(review, options.context);
 progress.update(undefined, options);
 assert.equal(progress.element.hidden, false);
 assert.equal(progress.element.querySelector('.progress-label').textContent, 'Needs you');
 progress.element.querySelector('.composer-progress').open = false;
 const actions = [...approval.element.querySelectorAll('.inline-approval-actions button')];
 assert.deepEqual(actions.map(button => button.getAttribute('aria-label')), ['Decline', 'Allow once', 'Always for this folder', 'Full filesystem access']);
 assert.ok(actions.every(button => !button.textContent && button.querySelector('svg') && button.title));
 assert.equal(actions.find(button => button.classList.contains('approval-primary')), actions[1]);
 assert.match(approval.element.querySelector('.inline-approval-scope').textContent, /write · \/workspace\/notes/);
 const details = approval.element.querySelector('.inline-approval-details');
 assert.equal(details.hidden, true);
 assert.equal(approval.reveal('other-chat', review.id), false);
 assert.equal(approval.reveal(options.context, review.id), true);
 const toggle = approval.element.querySelector('.inline-approval-toggle');
 assert.equal(document.activeElement, toggle);
 assert.equal(toggle.getAttribute('aria-expanded'), 'true');
 assert.match(details.textContent, /Edit notes.md/);
 assert.match(details.querySelector('pre').textContent, /"folder": "\/workspace\/notes"/);
 approval.update({ ...review }, options.context);
 progress.update({ id: 'file-chat', active: true, steps: [{ id: 'filesystem', text: 'Filesystem', state: 'waiting' }] }, options);
 assert.equal(details.hidden, false);
 toggle.click();
 assert.equal(details.hidden, true);
 for (const button of actions) button.click();
 assert.deepEqual(decisions, [[review.id, options.context, false, undefined], [review.id, options.context, true, 'once'],
  [review.id, options.context, true, 'always'], [review.id, options.context, true, 'full']]);
 approval.update(undefined, options.context);
 progress.update(undefined, options);
 assert.equal(progress.element.hidden, true);
 assert.equal(approval.element.querySelectorAll('.inline-approval-actions button').length, 0);
});

test('inline scheduling, MCP and generic approvals preserve their choices', () => {
 const decisions = [], corrections = [];
 const approval = inlineApproval({
  choose: (review, owner, approved, choice) => decisions.push([review.id, approved, choice]),
  correct: (review, owner) => corrections.push([review.id, owner]),
 });
 for (const [id, always] of [['scheduling', 'Always allow scheduling'], ['mcp', 'Always allow this MCP']]) {
  approval.update({ id, [id]: true, result: { title: 'Review', summary: 'Request summary' } }, 'chat');
  const actions = [...approval.element.querySelectorAll('.inline-approval-actions button')];
  assert.deepEqual(actions.map(button => button.title), ['Decline', 'Allow once', always]);
  for (const button of actions) button.click();
  assert.deepEqual(decisions.splice(0), [[id, false, undefined], [id, true, 'once'], [id, true, 'always']]);
 }
 approval.update({ id: 'generic', canCorrect: true, result: { title: 'Review', preview: { destination: 'Example' } } }, 'chat');
 assert.equal(approval.element.querySelector('.inline-approval-details').hidden, false);
 const actions = [...approval.element.querySelectorAll('.inline-approval-actions button')];
 assert.deepEqual(actions.map(button => button.title), ['Request correction', 'Decline', 'Approve this action']);
 approval.setEnabled(false);
 actions[2].click();
 assert.deepEqual(decisions, []);
 approval.setEnabled(true);
 for (const button of actions) button.click();
 assert.deepEqual(corrections, [['generic', 'chat']]);
 assert.deepEqual(decisions, [['generic', false, undefined], ['generic', true, undefined]]);
});
