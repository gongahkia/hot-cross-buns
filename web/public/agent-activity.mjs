import { element } from './text.mjs';
import { recordedEdit } from './edit-replay.mjs';

const states = { proposed: 'Proposed', executing: 'Executing', committed: 'Committed', failed: 'Failed', cancelled: 'Cancelled', interrupted: 'Interrupted' };
const fileName = path => path.split(/[\\/]/).at(-1);
const button = (label, action) => {
  const node = element('button', label, 'quiet'); node.type = 'button'; node.addEventListener('click', action); return node;
};
const identity = (entry, change) => JSON.stringify([entry.scope, entry.agent, change.path]);

export function agentActivityPanel(host, { request, openCommand, clock = globalThis, motion } = {}) {
  const controls = element('div', undefined, 'preview-actions');
  const follow = element('input'); follow.type = 'checkbox';
  const label = element('label', ' Follow edits'); label.prepend(follow);
  const status = element('p', '', 'hint'); status.setAttribute('role', 'status');
  const list = element('div', undefined, 'agent-operation-list');
  const detail = element('section', undefined, 'agent-edit-preview');
  controls.append(label, button('Refresh', () => void refresh()));
  host.append(controls, status, detail, list);
  let active = false, timer, pending, operations = [], signature = '', generation = 0, version = 0;
  let stopPlayer, selection;
  const seen = new Set();
  function stop(final = false) { stopPlayer?.(final); stopPlayer = undefined; }
  function pause() { follow.checked = false; }
  for (const event of ['pointerdown', 'keydown', 'wheel', 'touchstart']) {
    detail.addEventListener(event, pause, { capture: true, passive: true });
  }
  follow.addEventListener('change', () => {
    if (!follow.checked) return;
    for (const op of operations.slice(0, -1)) seen.add(op.id);
    if (selection) seen.add(selection.operation.id);
    next();
  });

  function next() {
    if (!active || !follow.checked || selection?.busy) return;
    const op = operations.find(value => value.state === 'committed' && value.resources?.length &&
      value.resources.some(item => !seen.has(value.id + '\x00' + item.path)) && !seen.has(value.id));
    if (!op) return;
    const item = op.resources.find(value => !seen.has(op.id + '\x00' + value.path));
    void select(op, item, true);
  }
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
      for (const change of op.resources || []) {
        const link = button(fileName(change.path), () => { pause(); void select(op, change, false); });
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
      if (selection?.automatic && selection.busy && newer(selection.operation, selection.change)) {
        version++; stop(); detail.replaceChildren(); selection = undefined;
      }
      for (const old of seen) if (!operations.some(op => old === op.id || old.startsWith(op.id + '\x00'))) seen.delete(old);
      next();
    } catch (error) {
      if (active && token === generation) status.textContent = error.message || 'Could not load agent activity.';
    } finally {
      if (pending === token) pending = undefined;
    }
  }
  function newer(operation, change) {
    return operations.some(op => op.id > operation.id && op.resources?.some(item => identity(op, item) === identity(operation, change)));
  }
  async function select(operation, change, automatic) {
    const token = ++version;
    stop();
    selection = { operation, change, automatic, busy: true };
    seen.add(operation.id + '\x00' + change.path);
    const toolbar = element('div', undefined, 'preview-actions');
    const heading = element('strong', change.path);
    const replay = button('Replay', () => void select(operation, change, false)); replay.hidden = true;
    const skip = button('Skip replay', () => stop(true)); skip.hidden = true;
    const content = element('div');
    toolbar.append(heading, replay, skip);
    detail.replaceChildren(toolbar, element('p', operation.agent + ' · ' + operation.scope + ' · Recorded edit', 'hint'), content);
    const valid = () => active && version === token && (!automatic || !newer(operation, change));
    try {
      if (!valid()) { selection.busy = false; detail.replaceChildren(); next(); return; }
      const view = await request({ id: operation.id, path: change.path });
      if (!valid()) return;
      if ((view.before || '') !== (change.before || '') || (view.after || '') !== (change.after || '')) throw new Error('The recorded revision changed. Select it again.');
      skip.hidden = false;
      const options = {
        valid, motion, clock,
        follow: node => { if (follow.checked) node.scrollIntoView?.({ block: 'nearest', inline: 'nearest' }); },
        done: () => queueMicrotask(() => {
          if (!valid()) return;
          selection.busy = false; replay.hidden = false; skip.hidden = true; next();
        }),
      };
      stopPlayer = recordedEdit(content, view, options);
    } catch (error) {
      if (!valid()) return;
      content.replaceChildren(element('p', error.message || 'Could not load the edit.', 'issue'));
      selection.busy = false; next();
    }
  }
  return {
    activate() {
      if (active) return;
      active = true; generation++;
      void refresh(); timer = clock.setInterval(refresh, 900);
    },
    deactivate() {
      active = false; generation++; version++;
      clock.clearInterval(timer); pending = undefined;
      stop(); detail.replaceChildren(); selection = undefined;
      pause();
    },
  };
}
