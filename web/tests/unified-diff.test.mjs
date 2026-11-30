import assert from 'node:assert/strict';
import test from 'node:test';
import { parseUnifiedDiff } from '../public/unified-diff.mjs';

const file = (name, body) => 'diff --git a/' + name + ' b/' + name + '\n--- a/' + name + '\n+++ b/' + name + '\n' + body + '\n';
const hunk = (before, after, rows, title = '') => {
  const oldCount = rows.filter(row => !row.startsWith('+')).length;
  const newCount = rows.filter(row => !row.startsWith('-')).length;
  return ['@@ -' + before + ',' + oldCount + ' +' + after + ',' + newCount + ' @@ ' + title, ...rows].join('\n');
};

test('reindented code is paired while deleted control flow retains normal emphasis', () => {
  const rows = [
    ' function choose() {',
    '-  if (pending) {',
    '-    waitForCache();',
    '-  } else {',
    '-    const value = compute();',
    '-    if (value) {',
    '-      save(value);',
    '-    }',
    '-    publish(value);',
    '+  const value = compute();',
    '+  if (value) {',
    '+    save(value);',
    '   }',
    '+  publish(value);',
    ' }',
  ];
  // Model a hunk where the original context anchor for the closing brace
  // differs from the brace that belongs to the reused, indented block.
  const [parsed] = parseUnifiedDiff(file('src/choose.js', hunk(41, 52, rows, 'choose')));
  assert.deepEqual(parsed.blocks, [{id:1,kind:'reindented',length:5}]);
  const displayed = parsed.hunks[0].rows;
  assert.equal(displayed.find(row => row.text.includes('waitForCache')).block, undefined);
  assert.equal(displayed.filter(row => row.kind === 'removed' && row.block).length, 5);
  assert.equal(displayed.filter(row => row.kind === 'added' && row.block).length, 4);
  assert.equal(displayed.find(row => row.kind === 'removed' && row.blockStart).oldLine, 45);
  assert.equal(displayed.find(row => row.kind === 'added' && row.blockStart).newLine, 53);
  assert.deepEqual(displayed.map(row => ({removed:'-',added:'+',context:' '})[row.kind] + row.text), rows);
});

test('same-file relocation crosses hunks while ambiguous repeats and edited text keep normal emphasis', () => {
  const block = ['record();','flush();','notify();'];
  const prefixes = (rows, prefix) => rows.map(row => prefix + row);
  const removal = hunk(10, 10, prefixes(block, '-'));
  const addition = hunk(37, 34, prefixes(block, '+'));
  const [moved] = parseUnifiedDiff(file('src/job.js', removal + '\n' + addition));
  assert.deepEqual(moved.blocks, [{id:1,kind:'relocated',length:3}]);
  const [ambiguous] = parseUnifiedDiff(file('src/job.js', removal + '\n' + hunk(21, 18, prefixes(block,'-')) + '\n' + addition));
  assert.deepEqual(ambiguous.blocks, []);
  const [changed] = parseUnifiedDiff(file('src/job.js', removal + '\n' + hunk(37, 34, prefixes(['record();','flush();','notify(); '],'+'))));
  assert.deepEqual(changed.blocks, []);
  const [tabs] = parseUnifiedDiff(file('src/job.js', hunk(1, 1, [...prefixes(block,'-\t'), ...prefixes(block,'+    ')])));
  assert.deepEqual(tabs.blocks, []);
});

test('parses literal marker-looking content, EOF flags, CRLF, and metadata-only files', () => {
  const source = file('src/example.txt', '@@ -2 +2 @@\n--- still text\n+++ still text\n\\ No newline at end of file');
  const [parsed, binary, rename] = parseUnifiedDiff(source +
    'diff --git a/icon.bin b/icon.bin\nGIT binary patch\nliteral 2\nHcmZQzU|;|M\n\n' +
    'diff --git a/old.js b/new.js\nsimilarity index 100%\nrename from old.js\nrename to new.js\n');
  assert.deepEqual(parsed.hunks[0].rows, [
    {kind:'removed',oldLine:2,newLine:null,text:'-- still text'},
    {kind:'added',oldLine:null,newLine:2,text:'++ still text',noNewline:true},
  ]);
  assert.equal(binary.status, 'Binary change');
  assert.equal(rename.status, 'Renamed file');
  assert.deepEqual([rename.oldPath,rename.newPath], ['old.js','new.js']);
  assert.deepEqual(parseUnifiedDiff(source.replaceAll('\n','\r\n'))[0].hunks, parsed.hunks);
  const [mixed] = parseUnifiedDiff(file('file.txt', '@@ -1 +1 @@\n-old\r\n+new'));
  assert.equal(mixed.hunks[0].rows[0].text, 'old\r');
});

test('Git mnemonic prefixes are removed and real one-letter directories stay in the path', () => {
  const rows = '\n@@ -1 +1 @@\n-old\n+new\n';
  const mnemonic = 'diff --git c/greeting.js w/greeting.js\n--- c/greeting.js\n+++ w/greeting.js' + rows;
  const plain = 'diff --git w/greeting.js w/greeting.js\n--- w/greeting.js\n+++ w/greeting.js' + rows;
  assert.equal(parseUnifiedDiff(mnemonic)[0].newPath,'greeting.js');
  assert.equal(parseUnifiedDiff(plain)[0].newPath,'w/greeting.js');
});

test('parsed rows faithfully account for old and new lines and disclose truncated input through the caller', () => {
  const source = '--- old.txt\n+++ new.txt\n@@ -8,2 +12,3 @@ example\n before\n-old\n+replacement\n+late';
  assert.equal(parseUnifiedDiff(source)[0].hunks[0].rows.at(-1).newLine, 14);
  const truncated = parseUnifiedDiff(source.slice(0, -2), {truncated:true});
  assert.equal(truncated[0].hunks[0].rows.at(-1).text, 'replacement');
  assert.equal(parseUnifiedDiff(source.slice(0, source.lastIndexOf('\n'))), null);
  assert.equal(parseUnifiedDiff(source + '\n+unexpected line\n'), null);
  assert.equal(parseUnifiedDiff('@@@ -1 -1 +1 @@@\n++combined\n'), null);
  assert.equal(parseUnifiedDiff('plain diff-ish text'), null);
  assert.equal(parseUnifiedDiff('x\n'.repeat(4000)), null);
});
