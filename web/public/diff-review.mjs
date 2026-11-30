import { codeBlock, element, highlightedCode } from './text.mjs';
import { icon } from './icons.mjs';
import { parseUnifiedDiff } from './unified-diff.mjs';

function fileTitle(file) {
  if (file.oldPath && file.newPath && file.oldPath !== file.newPath) return file.oldPath + ' → ' + file.newPath;
  return file.newPath || file.oldPath || 'Patch changes';
}

function fileLanguage(path = '') {
  const name = path.split('/').at(-1).toLowerCase();
  const extension = name.includes('.') ? name.split('.').at(-1) : name;
  if (['jsx', 'mjs', 'cjs'].includes(extension)) return 'javascript';
  return extension === 'tsx' ? 'typescript' : extension;
}

function hunkView(hunk, language) {
  const section = element('section', undefined, 'diff-hunk');
  const heading = element('h4', undefined, 'diff-hunk-title');
  heading.append(element('span', '−' + hunk.oldStart + ',' + hunk.oldCount + '  +' + hunk.newStart + ',' + hunk.newCount));
  if (hunk.title) heading.append(element('code', hunk.title));
  const scroll = element('div', undefined, 'diff-hunk-scroll');
  scroll.tabIndex = 0;
  scroll.setAttribute('role', 'region');
  scroll.setAttribute('aria-label', 'Changes near line ' + hunk.newStart);
  const table = element('table', undefined, 'diff-lines');
  const head = element('thead', undefined, 'sr-only'), labels = element('tr');
  for (const label of ['Old line', 'New line', 'Change', 'Source']) {
    const cell = element('th', label);
    cell.scope = 'col';
    labels.append(cell);
  }
  head.append(labels);
  const body = element('tbody');
  for (const row of hunk.rows) {
    const line = element('tr', undefined, 'diff-line diff-' + row.kind);
    if (row.block) line.classList.add('diff-reused');
    const sign = row.kind === 'added' ? '+' : row.kind === 'removed' ? '−' : '';
    const marker = element('td', sign, 'diff-sign');
    if (row.kind !== 'context') marker.setAttribute('aria-label', row.kind === 'added' ? 'Added' : 'Removed');
    const source = element('td', undefined, 'diff-line-source');
    const code = language && row.text.length <= 2048 ? highlightedCode(row.text, language) : element('code', row.text);
    source.append(code);
    if (row.blockStart) {
      const label = element('span', 'Block ' + row.block.id + ' · ' + row.block.kind, 'diff-block-label');
      label.title = row.block.length + ' matching lines in the old and new versions';
      source.append(label);
    }
    if (row.noNewline) source.append(element('span', 'No final newline', 'diff-block-label'));
    line.append(element('td', row.oldLine, 'diff-number'), element('td', row.newLine, 'diff-number'), marker, source);
    body.append(line);
  }
  table.append(head, body);
  scroll.append(table);
  section.append(heading, scroll);
  return section;
}

function fileView(file) {
  const section = element('details', undefined, 'diff-file');
  section.open = true;
  const summary = element('summary', undefined, 'diff-file-summary');
  const title = fileTitle(file), path = element('span', title, 'diff-file-path');
  path.title = title;
  summary.append(icon('chevron-right'), path);
  const stats = element('span', undefined, 'diff-file-stats');
  if (file.added) stats.append(element('span', '+' + file.added, 'diff-add-count'));
  if (file.removed) stats.append(element('span', '−' + file.removed, 'diff-remove-count'));
  if (file.status) stats.append(element('span', file.status));
  summary.append(stats);
  section.append(summary);
  if (file.blocks.length) section.append(element('p', file.blocks.length + (file.blocks.length === 1 ? ' reused block' : ' reused blocks'), 'diff-file-note'));
  const rows = file.hunks.reduce((count, hunk) => count + hunk.rows.length, 0);
  const language = rows <= 1000 ? fileLanguage(file.newPath || file.oldPath || undefined) : '';
  for (const hunk of file.hunks) section.append(hunkView(hunk, language));
  return section;
}

export function diffReview(source, truncated) {
  const files = parseUnifiedDiff(source, { truncated });
  if (!files) return codeBlock(source, 'diff');
  const review = element('section', undefined, 'diff-review');
  review.setAttribute('aria-label', 'Diff review');
  const controls = element('div', undefined, 'diff-view-controls');
  const choices = element('div', undefined, 'diff-view-choices');
  choices.setAttribute('role', 'group');
  choices.setAttribute('aria-label', 'Diff view');
  const changes = element('button', 'Changes', 'quiet'), raw = element('button', 'Patch source', 'quiet');
  changes.type = raw.type = 'button';
  const filesPane = element('div', undefined, 'diff-files'), rawPane = element('div');
  filesPane.append(...files.map(fileView));
  function showRaw(value) {
    changes.setAttribute('aria-pressed', String(!value));
    raw.setAttribute('aria-pressed', String(value));
    filesPane.hidden = value;
    rawPane.hidden = !value;
    if (value && !rawPane.firstChild) rawPane.append(codeBlock(source, 'diff'));
  }
  changes.onclick = () => showRaw(false);
  raw.onclick = () => showRaw(true);
  choices.append(changes, raw);
  controls.append(choices, element('span', files.length + (files.length === 1 ? ' file' : ' files'), 'hint'));
  review.append(controls, filesPane, rawPane);
  showRaw(false);
  return review;
}
