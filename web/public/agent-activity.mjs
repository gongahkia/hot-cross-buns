import { element } from './text.mjs';

const states = { proposed: 'Proposed', executing: 'Executing', committed: 'Committed', failed: 'Failed', cancelled: 'Cancelled', interrupted: 'Interrupted' };
const fileName = path => path.split(/[\\/]/).at(-1);
const button = (label, action) => {
  const node = element('button', label, 'quiet'); node.type = 'button'; node.addEventListener('click', action); return node;
};

export function agentEditFollower({ request, open, blocked = () => false, clock = globalThis, now = Date.now }) {
  let current, timer;
  const cursor = () => String(BigInt(now()) * 1000000n).padStart(20, '0');
  async function scan(state) {
    if (state.reading) { state.rescan = true; return; }
    state.reading = true;
    const since = state.since;
    try {
      const { operations } = await request(state.context, { children: true, since });
      if (state !== current || since !== state.since || state.dismissed || blocked()) return;
      for (const operation of operations) {
        if (operation.id < since || operation.state !== 'committed' || !operation.resources?.length ||
            !['Live file', 'Staged code'].includes(operation.scope)) continue;
        const key = JSON.stringify([operation.source, operation.id]);
        if (state.shown.has(key)) continue;
        state.shown.add(key);
        open(state.context, operation);
      }
    } catch { /* The journal is best-effort UI evidence. The next scan can recover it. */ }
    finally {
      state.reading = false;
      if (state === current && state.rescan) {
        state.rescan = false;
        void scan(state);
      }
    }
  }
  return {
    observe(context, working) {
      if (context !== current?.context) {
        clock.clearInterval(timer);
        current = context && { context, since: cursor(), shown: new Set() };
      }
      if (!current || Boolean(current.working) === Boolean(working)) return;
      current.working = working;
      clock.clearInterval(timer);
      if (working) {
        if (current.dismissed) current.since = cursor();
        current.dismissed = false;
        const state = current;
        timer = clock.setInterval(() => void scan(state), 900);
      }
      void scan(current);
    },
    dismiss() { if (current) current.dismissed = true; },
  };
}

export function agentActivityPanel(host, { request, openCommand, openFiles, clock = globalThis } = {}) {
  const controls = element('div', undefined, 'preview-actions');
  const status = element('p', '', 'hint'); status.setAttribute('role', 'status');
  const list = element('div', undefined, 'agent-operation-list');
  controls.append(button('Refresh', () => void refresh()));
  host.append(controls, status, list);
  let active = false, timer, pending, operations = [], signature = '', generation = 0;

  function draw() {
    const updated = JSON.stringify(operations);
    if (signature === updated) return;
    signature = updated;
    const previous = list.contains(document.activeElement) ? document.activeElement.dataset.operation : undefined;
    const links = [], rows = [];
    for (const op of operations.toReversed()) {
      const row = element('section', undefined, 'agent-operation');
      const title = op.command?.argv?.[0] || op.path && fileName(op.path) || (op.kind === 'session' ? 'Agent session' : 'File changes');
      row.append(element('strong', title), element('p', [states[op.state] || op.state, op.agent, op.scope].filter(Boolean).join(' · '), 'hint'));
      if (op.command) {
        const link = button('Open output', () => openCommand(op, link));
        link.dataset.operation = op.id; links.push(link); row.append(link);
      } else if (op.error) row.append(element('p', op.error, 'issue'));
      if (op.omitted) row.append(element('p', 'Some files could not be captured for replay.', 'hint'));
      const resources = op.resources || [];
      if (resources.length > 1) {
        const group = button('Open all changed files', () => openFiles(op, resources, group));
        group.dataset.operation = op.id; links.push(group); row.append(group);
      }
      for (const change of resources) {
        const link = button(fileName(change.path), () => openFiles(op, [change], link));
        link.dataset.operation = op.id + '\x00' + change.path; link.title = change.path;
        links.push(link); row.append(link);
      }
      rows.push(row);
    }
    list.replaceChildren(...(operations.length ? rows : []));
    if (previous) links.find(link => link.dataset.operation === previous)?.focus({ preventScroll: true });
  }
  async function refresh() {
    if (!active || pending) return;
    const token = generation;
    pending = token;
    try {
      const result = await request({});
      if (!active || token !== generation) return;
      operations = result.operations || [];
      status.textContent = operations.length ? '' : 'Edits and commands from this conversation will appear here.';
      draw();
    } catch (error) {
      if (active && token === generation) status.textContent = error.message || 'Could not load agent activity.';
    } finally {
      if (pending === token) pending = undefined;
    }
  }
  return {
    activate() {
      if (active) return;
      active = true; generation++;
      void refresh(); timer = clock.setInterval(refresh, 900);
    },
    deactivate() {
      active = false; generation++;
      clock.clearInterval(timer); pending = undefined;
    },
  };
}
