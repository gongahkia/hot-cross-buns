const maxPatchLines = 3000;
const seedLength = 3;
const meaningful = /[\p{L}\p{N}]/u;
const hunkHeader = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(?: ?(.*))?$/;

function patchPath(value, prefix) {
  const path = value.split('\t', 1)[0].replace(/^"(.*)"$/, '$1');
  if (path === '/dev/null') return null;
  return prefix && path.startsWith(prefix + '/') ? path.slice(prefix.length + 1) : path;
}

function gitPrefixes(oldPath, newPath) {
  const before = /^([a-z1-2])\//.exec(oldPath)?.[1];
  const after = /^([a-z1-2])\//.exec(newPath)?.[1];
  return before !== after && /^(?:a:b|b:a|[ciow]:[ciow]|1:2|2:1)$/.test(before + ':' + after) ? [before, after] : [];
}

function newFile(oldPath, newPath, git = false) {
  return { oldPath, newPath, git, headers: false, status: '', hunks: [], added: 0, removed: 0, blocks: [] };
}

// Parse hunk bodies by their declared line counts. A changed code line can
// itself begin with --- or +++, so prefixes alone cannot delimit files.
export function parseUnifiedDiff(source, { truncated = false } = {}) {
  if (typeof source !== 'string' || source.length > 128 * 1024) return null;
  const lines = source.split('\n');
  if (lines.length > maxPatchLines + 1) return null;
  if (truncated || lines.at(-1) === '') lines.pop();
  const firstHeader = lines.find(line => /^(?:diff --git |--- |@@ )/.test(line));
  const crlf = firstHeader?.endsWith('\r');
  let file, hunk, oldNumber, newNumber, oldEnd, newEnd;
  const files = [];
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].replace(/\r$/, '');
    if (line === '\\ No newline at end of file' && hunk?.rows.length) {
      hunk.rows.at(-1).noNewline = true;
      continue;
    }
    if (hunk && (oldNumber < oldEnd || newNumber < newEnd)) {
      const prefix = line[0];
      if (![' ', '+', '-'].includes(prefix)) return null;
      const oldLine = prefix === '+' ? null : oldNumber++;
      const newLine = prefix === '-' ? null : newNumber++;
      if (oldNumber > oldEnd || newNumber > newEnd) return null;
      const kind = prefix === '-' ? 'removed' : prefix === '+' ? 'added' : 'context';
      hunk.rows.push({ kind, oldLine, newLine, text: (crlf ? line : lines[i]).slice(1) });
      if (kind !== 'context') file[kind]++;
      continue;
    }
    hunk = undefined;
    if (line.startsWith('diff --git ')) {
      const raw = line.slice(11);
      const paths = /^(?:"([^"]+)"|([a-z1-2]\/.+?)) (?:"([^"]+)"|([a-z1-2]\/.+))$/.exec(raw);
      const simple = /^(\S+) (\S+)$/.exec(raw);
      const before = paths && (paths[1] || paths[2]) || simple?.[1] || '';
      const after = paths && (paths[3] || paths[4]) || simple?.[2] || '';
      const prefixes = gitPrefixes(before, after);
      file = newFile(patchPath(before, prefixes[0]), patchPath(after, prefixes[1]), true);
      file.prefixes = prefixes;
      files.push(file);
      continue;
    }
    if (line.startsWith('--- ') && lines[i + 1]?.startsWith('+++ ')) {
      if (!file?.git || file.headers || file.hunks.length) {
        file = newFile(null, null);
        files.push(file);
      }
      file.headers = true;
      const before = patchPath(line.slice(4)), after = patchPath(lines[++i].slice(4).replace(/\r$/, ''));
      const prefixes = file.git && before && after ? gitPrefixes(before, after) : file.prefixes ?? [];
      file.oldPath = before && patchPath(before, prefixes[0]);
      file.newPath = after && patchPath(after, prefixes[1]);
      continue;
    }
    const header = hunkHeader.exec(line);
    if (header) {
      if (!file) files.push(file = newFile(null, null));
      const [, oldStart, oldCount = '1', newStart, newCount = '1', title = ''] = header;
      oldNumber = Number(oldStart);
      newNumber = Number(newStart);
      oldEnd = oldNumber + Number(oldCount);
      newEnd = newNumber + Number(newCount);
      if (![oldEnd, newEnd].every(Number.isSafeInteger)) return null;
      hunk = { oldStart: oldNumber, oldCount: Number(oldCount), newStart: newNumber, newCount: Number(newCount), title, rows: [] };
      file.hunks.push(hunk);
      continue;
    }
    if (line.startsWith('@@')) return null;
    if (file?.hunks.length && /^[+ -]/.test(line)) {
      // An emailed Git patch can end with a signature separator.
      if (line === '-- ' && i === lines.length - 2 && /^\d+(?:\.\d+)+\S*$/.test(lines[i + 1].trim())) break;
      return null;
    }
    if (file && (/^Binary files .+ differ$/.test(line) || line === 'GIT binary patch')) file.status = 'Binary change';
    if (file && /^new file mode /.test(line)) file.status = 'Added file';
    if (file && /^deleted file mode /.test(line)) file.status = 'Deleted file';
    if (file && /^new mode /.test(line)) file.status = 'Mode change';
    const transfer = /^(rename|copy) (from|to) (.+)$/.exec(line);
    if (file && transfer) {
      file[transfer[2] === 'from' ? 'oldPath' : 'newPath'] = patchPath(transfer[3]);
      file.status = transfer[1] === 'rename' ? 'Renamed file' : 'Copied file';
    }
  }
  if (hunk && (oldNumber < oldEnd || newNumber < newEnd) && !truncated) return null;
  if (!files.length || files.some(item => !item.hunks.length && !item.status)) return null;
  for (const item of files) markReusedBlocks(item);
  return files;
}

function seeds(hunks, lineNumber) {
  const index = new Map();
  for (const [hunk, entry] of hunks.entries()) {
    const lines = entry.rows.filter(row => row[lineNumber] !== null).map(row => {
      const indent = /^[\t ]*/.exec(row.text)[0];
      return { row, indent, body: row.text.slice(indent.length) };
    });
    for (let start = 0; start <= lines.length - seedLength; start++) {
      const window = lines.slice(start, start + seedLength);
      if (!window.some(line => meaningful.test(line.body))) continue;
      const key = JSON.stringify(window.map(line => [line.body, !!line.row.noNewline]));
      index.set(key, index.has(key) ? null : { hunk, lines, start });
    }
  }
  return index;
}

function indentationShift(before, after) {
  if (before === after) return '';
  if (before.startsWith(after)) return '-' + before.slice(after.length);
  if (after.startsWith(before)) return '+' + after.slice(before.length);
  return null;
}

function extendMatch(before, after, seen, budget) {
  const a = before.lines, b = after.lines;
  const diagonal = after.start - before.start;
  const track = before.hunk + ':' + after.hunk + ':' + diagonal;
  if (before.start < (seen.get(track) ?? -1)) return null;
  let shift;
  for (let n = 0; n < seedLength; n++) {
    const left = a[before.start + n], right = b[after.start + n];
    if (!left.body) continue;
    const value = indentationShift(left.indent, right.indent);
    if (value === null || shift !== undefined && value !== shift) return null;
    shift = value;
  }
  const matches = i => {
    if (--budget.remaining < 0) return false;
    const left = a[i], right = b[i + diagonal];
    return left && right && left.body === right.body && !!left.row.noNewline === !!right.row.noNewline &&
      (!left.body || indentationShift(left.indent, right.indent) === shift);
  };
  let start = before.start, end = start + seedLength;
  while (matches(start - 1)) start--;
  while (matches(end)) end++;
  if (budget.remaining < 0) return null;
  seen.set(track, end - seedLength + 1);
  const ambiguousBoundary = i => {
    const left = a[i], right = b[i + diagonal];
    return !meaningful.test(left.body) && left.row !== right.row &&
      (left.row.kind === 'context' || right.row.kind === 'context');
  };
  // A delimiter may be the only reason Git anchors these two regions.
  // Keep it inside a proven block, but don't consume it at an uncertain edge.
  while (start < end && ambiguousBoundary(start)) start++;
  while (start < end && ambiguousBoundary(end - 1)) end--;
  if (end - start < seedLength) return null;
  const original = a.slice(start, end), revised = b.slice(start + diagonal, end + diagonal);
  if (original.filter(line => meaningful.test(line.body)).length < 2 ||
      !original.some(line => line.row.kind === 'removed') || !revised.some(line => line.row.kind === 'added')) return null;
  return { original, revised, kind: shift ? 'reindented' : 'relocated' };
}

// Unique three-line anchors avoid guessing which copy of a repeated block
// moved. Extend across context lines to account for ambiguous brace alignment.
// No match changes the patch, its signed rows, or either line number.
function markReusedBlocks(file) {
  const after = seeds(file.hunks, 'newLine'), seen = new Map(), candidates = [];
  const budget = { remaining: maxPatchLines * 16 };
  for (const [key, before] of seeds(file.hunks, 'oldLine')) {
    if (budget.remaining < 0) break;
    const next = after.get(key);
    if (!before || !next) continue;
    const match = extendMatch(before, next, seen, budget);
    if (match) candidates.push(match);
  }
  candidates.sort((a, b) => b.original.length - a.original.length);
  const usedOld = new Set(), usedNew = new Set();
  for (const { original, revised, kind } of candidates) {
    if (original.some(line => usedOld.has(line.row)) || revised.some(line => usedNew.has(line.row))) continue;
    const block = { id: file.blocks.length + 1, kind, length: original.length };
    file.blocks.push(block);
    for (const [lines, seen, change] of [[original, usedOld, 'removed'], [revised, usedNew, 'added']]) {
      let first = true;
      for (const { row } of lines) {
        seen.add(row);
        if (row.kind !== change) continue;
        row.block = block;
        row.blockStart = first;
        first = false;
      }
    }
  }
}
