import { element } from './text.mjs';
import { previewContent } from './attachments.mjs';

const segmenter = new Intl.Segmenter(undefined, { granularity: 'grapheme' });
export const graphemes = text => Array.from(segmenter.segment(text), item => item.segment);
const lines = text => text.match(/[^\n]*\n|[^\n]+$/g) || [];

export function editParts(before, after) {
  const parts = [];
  const same = text => { if (text) parts.push({ text }); };
  function replace(a, b) {
    if (a === b) { same(a); return; }
    const old = graphemes(a), next = graphemes(b);
    const length = Math.min(old.length, next.length);
    let start = 0, end = 0;
    while (start < length && old[start] === next[start]) start++;
    while (start + end < length && old[old.length - end - 1] === next[next.length - end - 1]) end++;
    same(old.slice(0, start).join(''));
    parts.push({ old: old.slice(start, old.length - end), next: next.slice(start, next.length - end) });
    same(old.slice(old.length - end).join(''));
  }
  if (before === after) { same(after); return parts; }
  const a = lines(before), b = lines(after);
  let prefix = 0, suffix = 0;
  while (prefix < Math.min(a.length, b.length) && a[prefix] === b[prefix]) prefix++;
  while (prefix + suffix < Math.min(a.length, b.length) && a[a.length - suffix - 1] === b[b.length - suffix - 1]) suffix++;
  same(a.slice(0, prefix).join(''));
  const x = a.slice(prefix, a.length - suffix), y = b.slice(prefix, b.length - suffix);
  // Bounded alignment keeps independent edits and moved blocks visible.
  if (x.length * y.length <= 96_000 && x.length + y.length <= 1200) {
    const columns = y.length + 1, matrix = new Uint16Array((x.length + 1) * columns);
    for (let i = x.length - 1; i >= 0; i--) for (let j = y.length - 1; j >= 0; j--) {
      const k = i * columns + j;
      matrix[k] = x[i] === y[j] ? 1 + matrix[k + columns + 1] : Math.max(matrix[k + columns], matrix[k + 1]);
    }
    let i = 0, j = 0, fromI = 0, fromJ = 0;
    while (i < x.length && j < y.length) {
      if (x[i] === y[j]) {
        replace(x.slice(fromI, i).join(''), y.slice(fromJ, j).join(''));
        same(x[i++]); j++;
        fromI = i; fromJ = j;
      } else if (matrix[(i + 1) * columns + j] >= matrix[i * columns + j + 1]) i++;
      else j++;
    }
    replace(x.slice(fromI).join(''), y.slice(fromJ).join(''));
  } else replace(x.join(''), y.join(''));
  same(a.slice(a.length - suffix).join(''));
  if (parts.filter(part => part.old).length > 24) {
    parts.length = 0;
    replace(before, after);
  }
  return parts;
}

export function textSteps(parts) {
  const edits = parts.flatMap((part, index) => part.old ? [{ ...part, index }] : []);
  const steps = [];
  // All removals precede insertions so a move is removed at its source first.
  for (const part of edits) if (part.old.length) {
    steps.push({ index: part.index, phase: 'removed', text: part.old.join(''), delay: edits.length > 8 ? 45 : 240 });
    steps.push({ index: part.index, phase: '', text: '', delay: 0 });
  }
  const size = edits.reduce((sum, edit) => sum + edit.next.length, 0);
  const chunk = size <= 120 ? 1 : Math.ceil(size / 80);
  for (const part of edits) for (let i = 0; i < part.next.length; i += chunk) {
    const length = Math.min(i + chunk, part.next.length);
    steps.push({ index: part.index, phase: 'inserted', next: part.next, length, delay: chunk === 1 ? 18 : 26 });
  }
  return steps;
}

// Presentation owns only its temporary DOM, input listeners and timer.
export function playSteps(host, steps, { render, finish, valid = () => true, motion, clock = globalThis }) {
  const events = ['pointerdown', 'keydown', 'wheel', 'touchstart'];
  let timer, active = true, index = 0;
  function stop(showFinal = false) {
    if (!active) return;
    active = false;
    clock.clearTimeout(timer);
    for (const event of events) host.removeEventListener(event, interrupt, true);
    motion?.removeEventListener?.('change', preference);
    if (showFinal && valid()) finish();
  }
  const interrupt = () => stop(true);
  const preference = event => { if (event.matches) stop(true); };
  function frame() {
    if (!active || !valid()) { stop(); return; }
    const step = steps[index++];
    if (!step) { stop(true); return; }
    render(step);
    timer = clock.setTimeout(frame, step.delay);
  }
  if (motion?.matches || !steps.length) { stop(true); return stop; }
  for (const event of events) host.addEventListener(event, interrupt, { capture: true, passive: true });
  motion?.addEventListener?.('change', preference);
  timer = clock.setTimeout(frame, 0);
  return stop;
}

export function textReplay(host, view, options = {}) {
  const parts = editParts(view.oldText, view.newText);
  const pre = element('pre', undefined, 'agent-edit-text');
  const spans = parts.map(part => element('span', part.text ?? part.old.join('')));
  pre.append(...spans); host.append(pre);
  let marker, followed;
  return playSteps(pre, textSteps(parts), {
    ...options,
    render(step) {
      const span = spans[step.index];
      span.textContent = step.next ? step.next.slice(0, step.length).join('') : step.text;
      span.className = step.phase && 'agent-edit-' + step.phase;
      marker?.classList.remove('agent-edit-caret');
      marker = span;
      if (step.phase) marker.classList.add('agent-edit-caret');
      if (step.phase && span !== followed) { options.follow?.(span); followed = span; }
    },
    finish() {
      parts.forEach((part, index) => {
        const span = spans[index];
        if (part.next) {
          span.replaceChildren(document.createTextNode(part.next.join('')));
          span.className = '';
        }
      });
      options.done?.();
    },
  });
}

const cellText = cell => cell?.formula ? '=' + cell.formula : cell?.value || '';
const letters = value => value > 26 ? letters(Math.floor((value - 1) / 26)) + letters((value - 1) % 26 + 1) : String.fromCharCode(64 + value);

export function workbookReplay(host, view, options = {}) {
  const controls = element('div', undefined, 'preview-actions');
  const grid = element('div');
  if (view.structure.length) {
    const summary = element('ul', undefined, 'agent-sheet-changes');
    for (const item of view.structure) summary.append(element('li', item));
    host.append(summary);
  }
  host.append(controls, grid);
  if (view.truncated) host.append(element('p', 'Some workbook changes exceed the replay limits.', 'hint'));
  if (!view.sheets.length) {
    if (!view.structure.length) grid.append(element('p', 'No supported workbook changes to display.', 'hint'));
    options.done?.();
    return () => {};
  }
  function picker(label) {
    const select = element('select', undefined, 'workbook-sheet-picker');
    select.setAttribute('aria-label', label); controls.append(select); return select;
  }
  const sheetPicker = picker('Changed worksheet'), regionPicker = picker('Changed cell');
  const note = element('p', '', 'hint'); grid.before(note);
  let current = 0, cellIndex = 0, stopAnimation;
  const labels = changes => ['formula', 'cache', 'style', 'value'].filter(key => changes[key]).map(key => ({ formula: 'Formula', cache: 'Recalculated value', style: 'Formatting', value: 'Cell value' })[key]);
  const option = (name, i) => { const item = element('option', name); item.value = String(i); return item; };
  view.sheets.forEach((sheet, i) => sheetPicker.append(option(sheet.name, i)));
  function show(animate) {
    stopAnimation?.();
    const sheet = view.sheets[current], changes = sheet.changes;
    regionPicker.replaceChildren(...changes.map((change, i) => option(change.address + ' · ' + labels(change).join(', '), i)));
    regionPicker.value = String(cellIndex);
    const visible = new Map(sheet.neighborhood.map(([r, c, value]) => [r + ':' + c, value]));
    for (const change of changes) visible.set(change.row + ':' + change.col, cellText(change.after));
    const pending = new Set(animate ? changes.map(change => change.address) : []);
    let bounds, table;
    function windowFor(change) {
      if (bounds && change.row >= bounds.row && change.row <= bounds.lastRow && change.col >= bounds.col && change.col <= bounds.lastCol) return;
      const row = Math.max(1, change.row - 3), col = Math.max(1, change.col - 2);
      const lastRow = Math.min(sheet.rows, row + 8), lastCol = Math.min(sheet.cols, col + 7);
      bounds = { row, col, lastRow, lastCol };
      const rows = [[ '', ...Array.from({ length: lastCol - col + 1 }, (_, r) => letters(col + r)) ]];
      for (let r = row; r <= lastRow; r++) rows.push([String(r), ...Array.from({ length: lastCol - col + 1 }, (_, c) => visible.get(r + ':' + (col + c)) || '')]);
      for (const item of changes) if (pending.has(item.address) && item.row >= row && item.row <= lastRow && item.col >= col && item.col <= lastCol) {
        rows[item.row - row + 1][item.col - col + 1] = cellText(item.before);
      }
      grid.replaceChildren(previewContent({ kind: 'table', rows }));
      table = grid.querySelector('table');
    }
    function target(change) {
      windowFor(change);
      return table.rows[change.row - bounds.row + 1].cells[change.col - bounds.col + 1];
    }
    function describe(change) {
      const cache = change.cache ? ' · ' + change.before.value + ' → ' + change.after.value : '';
      note.textContent = change.address + ' · ' + labels(change).join(', ') + cache;
    }
    const initial = changes[cellIndex];
    target(initial).classList.add('agent-cell-focus'); describe(initial);
    if (!animate) return;
    const steps = [], fast = changes.length > 12;
    for (const change of changes) {
      if (change.cache || change.style && !change.formula && !change.value) {
        steps.push({ change, phase: 'updated', text: cellText(change.after), final: true, delay: fast ? 60 : 330 });
        continue;
      }
      const before = cellText(change.before), after = cellText(change.after);
      if (before) {
        steps.push({ change, phase: 'removed', text: before, delay: fast ? 60 : 260 });
        steps.push({ change, phase: '', text: '', final: !after, delay: 0 });
      }
      const units = graphemes(after), chunk = fast ? Math.max(1, Math.ceil(units.length / 4)) : Math.max(1, Math.ceil(units.length / 30));
      for (let i = 0; i < units.length; i += chunk) {
        const end = Math.min(i + chunk, units.length);
        steps.push({ change, phase: 'inserted', text: units.slice(0, end).join(''), final: end === units.length, delay: fast ? 12 : 25 });
      }
    }
    let previous, followAddress;
    stopAnimation = playSteps(grid, steps, {
      ...options,
      render(step) {
        const cell = target(step.change);
        previous?.classList.remove('agent-edit-caret', 'agent-edit-removed', 'agent-edit-inserted', 'agent-edit-updated', 'agent-cell-focus');
        cell.textContent = step.text;
        if (step.phase) cell.classList.add('agent-edit-' + step.phase, 'agent-edit-caret');
        if (step.final) {
          pending.delete(step.change.address);
          if (step.change.after) visible.set(step.change.row + ':' + step.change.col, cellText(step.change.after));
          else visible.delete(step.change.row + ':' + step.change.col);
        }
        if (followAddress !== step.change.address) {
          followAddress = step.change.address; options.follow?.(cell); describe(step.change);
          regionPicker.value = String(changes.indexOf(step.change));
        }
        previous = cell;
      },
      finish() {
        cellIndex = Number(regionPicker.value) || 0;
        show(false);
        if (options.follow) options.follow(target(changes[cellIndex]));
        options.done?.();
      },
    });
  }
  sheetPicker.addEventListener('change', () => { current = Number(sheetPicker.value); cellIndex = 0; show(false); });
  regionPicker.addEventListener('change', () => { cellIndex = Number(regionPicker.value); show(false); });
  const replay = element('button', 'Replay sheet', 'quiet');
  replay.type = 'button'; replay.addEventListener('click', () => { cellIndex = 0; show(true); }); controls.append(replay);
  show(true);
  return (final = false) => {
    stopAnimation?.(final);
    if (!final) replay.disabled = true;
  };
}


export function recordedEdit(host, view, options) {
  if (view.extracted) host.append(element('p', 'Extracted document text', 'hint'));
  return (view.kind === 'workbook' ? workbookReplay : textReplay)(host, view, options);
}
