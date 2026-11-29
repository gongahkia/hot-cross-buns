import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';

const dom = new JSDOM('<textarea id="human">A human draft</textarea><div id="preview"></div>');
globalThis.window = dom.window;
globalThis.document = dom.window.document;
const preview = document.querySelector('#preview');

const result = await build({
  stdin: {
    contents: 'export * from "./public/edit-replay.mjs"; export * from "./public/agent-activity.mjs"; export * from "./public/local-browser.mjs";',
    resolveDir: fileURLToPath(new URL('..', import.meta.url)),
  },
  bundle: true, format: 'esm', write: false, platform: 'browser',
  define: { PACKAGE_VERSION: '"test"' },
  external: ['/vendor/mermaid-entry.mjs'],
  plugins: [{ name: 'local-browser-fixture', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/(math-entry|render-deps|icons-entry)\.mjs$/ }, args => ({
      path: fileURLToPath(new URL('..' + args.path.replace('/vendor', ''), import.meta.url)),
    }));
  } }],
});
const { editParts, textSteps, textReplay, workbookReplay, agentActivityPanel, localBrowser } =
  await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));

function clock() {
  const tasks = new Map();
  let seq = 0;
  const timer = (fn, repeat) => { tasks.set(++seq, { fn, repeat }); return seq; };
  return {
    setTimeout: fn => timer(fn, false), clearTimeout: id => tasks.delete(id),
    setInterval: fn => timer(fn, true), clearInterval: id => tasks.delete(id),
    step() {
      const next = [...tasks].find(([, task]) => !task.repeat);
      if (!next) return false;
      tasks.delete(next[0]); next[1].fn(); return true;
    },
    flush() { for (let i = 0; this.step(); i++) assert.ok(i < 500, 'rendering work exceeded budget'); },
    tick() { for (const {fn,repeat} of [...tasks.values()]) if (repeat) fn(); },
    get size() { return tasks.size; },
  };
}

function mount() { preview.replaceChildren(); return preview; }
const render = (oldText, newText, options) => textReplay(mount(), {oldText,newText}, options);
const turn = async () => { for (let i=0;i<8;i++) await Promise.resolve(); };

test('replacement masks its final text, then removes and reveals graphemes without touching the human draft', () => {
  const human = document.querySelector('#human');
  human.focus(); human.setSelectionRange(2, 7);
  const time = clock(), followed = [];
  render('a wrong result', 'a 👩🏽‍💻e\u0301 result', { clock:time, follow:span=>followed.push(span) });
  const text = preview.querySelector('pre');
  assert.equal(text.textContent,'a wrong result');
  time.step();
  assert.equal(preview.querySelector('.agent-edit-removed').textContent,'wrong');
  time.step();
  assert.equal(text.textContent,'a  result');
  time.step();
  assert.equal(preview.querySelector('.agent-edit-inserted').textContent,'👩🏽‍💻');
  time.step();
  assert.equal(text.textContent,'a 👩🏽‍💻e\u0301 result');
  time.flush();
  assert.equal(preview.querySelector('.agent-edit-caret'),null);
  assert.equal(followed.length,1);
  assert.deepEqual([human.value,human.selectionStart,human.selectionEnd,document.activeElement],['A human draft',2,7,human]);
  assert.equal(time.size,0);
});

test('disjoint edits, insertions, deletions, moves and large changes produce exact final text', () => {
  const examples = [
    ['', 'hello'], ['text',''],
    ['old\nanchor\nno\n','new\nanchor\nyes\n'],
    ['move me\nfirst\nsecond\n','first\nsecond\nmove me\n'],
    ['left\r\n👨‍👧‍👦'.repeat(4000), 'right\r\n🐈‍⬛'.repeat(3500)],
  ];
  for (const [before,after] of examples) {
    const parts=editParts(before,after);
    assert.equal(parts.map(part=>part.text??part.old.join('')).join(''),before);
    assert.equal(parts.map(part=>part.text??part.next.join('')).join(''),after);
    const steps=textSteps(parts);
    assert.ok(steps.length<=130);
    const firstInsert=steps.findIndex(step=>step.phase==='inserted');
    if (firstInsert!==-1) assert.ok(!steps.slice(firstInsert).some(step=>step.phase==='removed'));
    const time=clock();
    render(before,after,{clock:time});time.flush();
    assert.equal(preview.querySelector('pre').textContent,after);
  }
  assert.equal(editParts(examples[2][0],examples[2][1]).filter(part=>part.old).length,2);
});

test('interruption, obsolete revisions, reduced motion and closure cancel callbacks', () => {
  const time=clock();
  let valid=true;
  render('start','next',{clock:time,valid:()=>valid});
  time.step(); valid=false; time.flush();
  assert.equal(preview.querySelector('pre').textContent,'start');
  assert.equal(time.size,0);
  const stop=render('one','two',{clock:time}); time.step();
  preview.querySelector('pre').dispatchEvent(new dom.window.Event('wheel',{bubbles:true}));
  assert.equal(preview.querySelector('pre').textContent,'two');
  assert.equal(time.size,0);
  stop();
  render('one','two',{clock:time,motion:{matches:true}});
  assert.equal(preview.querySelector('pre').textContent,'two');
  assert.equal(time.size,0);
  const close=render('first','second',{clock:time}); close(); time.flush();
  assert.equal(preview.querySelector('pre').textContent,'first');
});

test('following newer revisions ignores a stale callback and stops polling when closed', async () => {
  const time=clock(), pending=new Map();
  const row=(id,before,after)=>({id, kind:'edit', agent:'Code',scope:'Staged code',state:'committed',resources:[{path:'same.txt',before,after}]});
  const first=row('1','a','b'), next=row('2','b','c');
  let operations=[first];
  const pane=agentActivityPanel(mount(),{clock:time,request:body=>body.id?
    new Promise(resolve=>pending.set(body.id,resolve)):Promise.resolve({operations})});
  pane.activate(); await turn();
  const follow=preview.querySelector('input'); follow.checked=true; follow.dispatchEvent(new dom.window.Event('change'));
  operations=[first,next]; time.tick(); await turn();
  pending.get('1')({kind:'text',oldText:'first',newText:'obsolete',before:'a',after:'b'});
  pending.get('2')({kind:'text',oldText:'second',newText:'latest',before:'b',after:'c'});
  await turn(); time.flush(); await turn();
  assert.equal(preview.querySelector('pre').textContent,'latest');
  assert.doesNotMatch(preview.textContent,/obsolete/);
  pane.deactivate(); assert.equal(time.size,0); assert.equal(preview.querySelector('pre'),null);
});

test('the existing sidebar opens the recorded command in its terminal output tab',async()=>{
  const sidebar=localBrowser();
  document.body.append(sidebar.element);
  const operation={id:'command-1',agent:'Hot Cross Buns',scope:'Staged code',state:'failed',command:{argv:['formatter'],exit_code:7}};
  sidebar.openActivity({context:'conversation',request:async body=>body.id?{...operation,error:'Command failed',command:{...operation.command,output:'real output',truncated:true}}:{operations:[operation]}});
  await turn();
  const output=[...sidebar.element.querySelectorAll('button')].find(node=>node.textContent==='Open output');
  assert.ok(output);
  output.click(); await turn();
  assert.equal(sidebar.element.querySelector('.terminal-output').textContent,'real output');
  assert.match(sidebar.element.querySelector('.browser-terminal').textContent,/failed · exit 7 · output truncated/i);
  sidebar.updateTerminals([], {context:'next conversation'});
  assert.equal(sidebar.element.hidden,true);
  sidebar.element.remove();
});

test('workbook grid replaces formula text in order and keeps adjacent cells stable',()=>{
  const time=clock(), item={address:'B1',row:1,col:2,before:{formula:'A1*2',value:'8'},after:{formula:'A1*3',value:'12'},formula:true};
  workbookReplay(mount(),{
    sheets:[{name:'Budget',rows:1,cols:3,changes:[item],neighborhood:[[1,1,'4'],[1,2,'=A1*3'],[1,3,'Elsewhere']]}],
    structure:[],truncated:false,
  },{clock:time});
  const values=()=>Array.from(preview.querySelector('table').rows[1].cells,entry=>entry.textContent);
  assert.deepEqual(values(),['1','4','=A1*2','Elsewhere']);
  time.step();
  assert.equal(preview.querySelector('.agent-edit-removed').textContent,'=A1*2');
  time.step(); assert.equal(values()[2],'');
  time.step(); assert.equal(values()[2],'=');
  time.flush();
  assert.deepEqual(values(),['1','4','=A1*3','Elsewhere']);
});
