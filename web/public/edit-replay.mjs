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
    steps.push({ index: part.index, phase: '', text: '', final: !part.next.length, delay: 0 });
  }
  const size = edits.reduce((sum, edit) => sum + edit.next.length, 0);
  const chunk = size <= 120 ? 1 : Math.ceil(size / 80);
  for (const part of edits) for (let i = 0; i < part.next.length; i += chunk) {
    const length = Math.min(i + chunk, part.next.length);
    steps.push({ index: part.index, phase: 'inserted', next: part.next, length, final: length === part.next.length, delay: chunk === 1 ? 18 : 26 });
  }
  return steps;
}

// Presentation owns only its temporary DOM, input listeners and timer.
export function playSteps(host, steps, { render, finish, started, leadIn = 0, valid = () => true, motion, clock = globalThis }) {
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
    if (index === 1) started?.();
    render(step);
    timer = clock.setTimeout(frame, step.delay);
  }
  if (motion?.matches || !steps.length) { stop(true); return stop; }
  for (const event of events) host.addEventListener(event, interrupt, { capture: true, passive: true });
  motion?.addEventListener?.('change', preference);
  timer = clock.setTimeout(frame, leadIn);
  return stop;
}

function markText(node, parts) {
  const walker = document.createTreeWalker(node, window.NodeFilter.SHOW_TEXT);
  const positions = [];
  let length = 0;
  while (walker.nextNode()) {
    const text = walker.currentNode;
    length += text.length;
    positions.push({ text, end: length });
  }
  function edge(range, method, offset) {
    const entry = positions.find(position => position.end >= offset);
    if (entry) range[method](entry.text, offset - entry.end + entry.text.length);
    else range[method](node, 0);
  }
  let offset = 0;
  const ranges = parts.map(part => {
    const start = offset;
    offset += part.text?.length ?? part.old.join('').length;
    if (!part.old) return;
    const range = document.createRange();
    edge(range, 'setStart', start);
    edge(range, 'setEnd', offset);
    return range;
  });
  const targets = new Array(ranges.length);
  for (let index = ranges.length - 1; index >= 0; index--) {
    const range = ranges[index];
    if (!range) continue;
    const mark = element('span', undefined, 'file-edit-target');
    mark.append(range.extractContents());
    range.insertNode(mark);
    targets[index] = mark;
  }
  return targets;
}

function textEdits(preview, original, result) {
  const node = preview.querySelector('pre > code, pre.document-text');
  if (!node || node.textContent !== original.text || original.language === 'diff') return;
  const parts = editParts(original.text, result.text);
  const targets = markText(node, parts);
  return textSteps(parts).map(step => ({
    ...step,
    target: targets[step.index],
    text: step.next ? step.next.slice(0, step.length).join('') : step.text,
  }));
}

function tableEdits(preview, original, result, cells = []) {
  const rows = Array.from({ length: Math.max(original.rows.length, result.rows.length) }, (_, row) => {
    const first = original.rows[row] || [], last = result.rows[row] || [];
    return Array.from({ length: Math.max(first.length, last.length) }, (_, col) => first[col] ?? '');
  });
  const table = previewContent({ ...original, rows }).querySelector('table');
  preview.querySelector('table').replaceWith(table);
  const noted = new Map(cells.map(cell => [cell.row + ':' + cell.col, cell.label]));
  const changes = [];
  for (const [row, values] of rows.entries()) {
    for (const [col, value] of values.entries()) {
      const label = noted.get(row + ':' + col);
      const next = result.rows[row]?.[col] ?? '';
      if (value === next && !label) continue;
      const target = table.rows[row].cells[col];
      if (label) target.title = label;
      target.classList.add('file-edit-target');
      changes.push({ target, text: next, phase: 'updated', final: true, delay: 300 });
    }
  }
  if (changes.length > 12) {
    return Array.from({ length: Math.ceil(changes.length / 12) }, (_, i) => changes.slice(i * 12, i * 12 + 12))
      .map(group => ({ group, delay: 160 }));
  }
  return changes;
}

export function presentFileEdit(preview, { original, result, cells }, options = {}) {
  const finish = () => {
    const final = (options.renderSource || previewContent)(result);
    preview.replaceChildren(...final.childNodes);
    options.done?.();
  };
  if (options.motion?.matches) { finish(); return () => {}; }
  let steps;
  if (original.kind === 'text' && result.kind === 'text') steps = textEdits(preview, original, result);
  if (original.kind === 'table' && result.kind === 'table') steps = tableEdits(preview, original, result, cells);
  let editing = [];
  return playSteps(preview, steps || [], {
    ...options, leadIn: options.leadIn ?? 1350, finish,
    render(frame) {
      const group = frame.group || [frame];
      for (const item of editing) item.target.classList.remove('file-edit-active', 'agent-edit-' + item.phase);
      for (const step of group) {
        step.target.textContent = step.text;
        step.target.classList.toggle('file-edit-target', !step.final);
        step.target.classList.add('file-edit-active');
        if (step.phase) step.target.classList.add('agent-edit-' + step.phase);
      }
      if (group[0].target !== editing[0]?.target) options.follow?.(group[0].target);
      editing = group;
    },
  });
}
