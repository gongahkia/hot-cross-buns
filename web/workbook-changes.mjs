const maxSheets = 16, maxEdits = 96, maxStructure = 48;
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

const cell = (value, styles = []) => value ? {
  value: String(value.value ?? '').slice(0, 1000),
  formula: String(value.formula || '').slice(0, 1000),
  type: value.valueType || '',
  style: styles[value.styleIndex || 0] || '',
} : null;

export function workbookChanges(before, after) {
  const left = new Map(before.map(sheet => [sheet.identity, sheet]));
  const right = new Map(after.map(sheet => [sheet.identity, sheet]));
  const structure = [], sheets = [];
  let truncated = false, remaining = maxEdits, remainingContext = 480;
  function note(label) {
    if (structure.length < maxStructure) structure.push(label);
    else truncated = true;
  }
  for (const identity of new Set([...right.keys(), ...left.keys()])) {
    const a = left.get(identity), b = right.get(identity), name = b?.name || a.name;
    if (!a) note('Sheet added · ' + name);
    else if (!b) note('Sheet removed · ' + name);
    else {
      if (a.name !== b.name) note('Sheet renamed · ' + a.name + ' → ' + b.name);
      if (a.id !== b.id) note('Sheet position changed · ' + name + ' · ' + (a.id + 1) + ' → ' + (b.id + 1));
      if (a.visibility !== b.visibility) note('Sheet visibility changed · ' + name);
      if (!same([a.maxRow, a.maxCol], [b.maxRow, b.maxCol])) note('Used range changed · ' + name + ' · ' + a.maxRow + ' × ' + a.maxCol + ' → ' + b.maxRow + ' × ' + b.maxCol);
      for (const [key, label] of [['rowSettings', 'Row settings'], ['columnSettings', 'Column settings'], ['merges', 'Merged ranges']]) {
        if (!same(a[key], b[key])) {
          const pairs = values => key === 'merges' ? values.map(value => [value, true]) : values;
          const prev = new Map(pairs(a[key])), next = new Map(pairs(b[key]));
          const dimensions = [...new Set([...prev.keys(), ...next.keys()])].filter(key => !same(prev.get(key), next.get(key)));
          note(label + ' changed · ' + name + ' · ' + dimensions.slice(0, 10).join(', ') + (dimensions.length > 10 ? ' …' : ''));
        }
      }
    }
    const prior = new Map((a?.cells || []).map(value => [value.address, value]));
    const next = new Map((b?.cells || []).map(value => [value.address, value]));
    const changes = [];
    for (const addr of new Set([...next.keys(), ...prior.keys()])) {
      const x = prior.get(addr), y = next.get(addr);
      const oldCell = cell(x, a?.styles), newCell = cell(y, b?.styles);
      if (x?.value === y?.value && x?.formula === y?.formula && x?.valueType === y?.valueType && oldCell?.style === newCell?.style) continue;
      if (remaining <= 0 || sheets.length >= maxSheets) { truncated = true; break; }
      const {row, col} = y || x;
      const formula = (x?.formula || '') !== (y?.formula || '');
      const cache = !formula && !!x?.formula && (x.value !== y?.value || x.valueType !== y?.valueType);
      const style = (oldCell?.style || a?.styles?.[0] || b?.styles?.[0] || '') !==
        (newCell?.style || b?.styles?.[0] || a?.styles?.[0] || '');
      const value = !formula && !cache && (String(x?.value ?? '') !== String(y?.value ?? '') || x?.valueType !== y?.valueType) && (!!x?.value || !!y?.value || !!x && !!y);
      if (!formula && !cache && !style && !value) continue;
      if ([x?.value, y?.value, x?.formula, y?.formula].some(text => String(text ?? '').length > 1000)) truncated = true;
      changes.push({ address: addr, row, col, before: oldCell, after: newCell, formula, cache, style, value });
      remaining--;
    }
    if (changes.length) {
      changes.sort((x, y) => x.row - y.row || x.col - y.col);
      const rows = Math.max(a?.maxRow || 1, b?.maxRow || 1);
      const cols = Math.max(a?.maxCol || 1, b?.maxCol || 1);
      // Reuse the preview grid and keep a bounded neighborhood around every change.
      const needed = new Set();
      for (const change of changes) {
        for (let r = Math.max(1, change.row - 3); r <= Math.min(rows, change.row + 5); r++) {
          for (let c = Math.max(1, change.col - 2); c <= Math.min(cols, change.col + 5); c++) needed.add(r + ':' + c);
        }
      }
      const neighborhood = (b?.cells || a?.cells || []).filter(value => needed.has(value.row + ':' + value.col))
        .slice(0, Math.min(240, remainingContext)).map(value => [value.row, value.col, String(value.formula ? '=' + value.formula : value.value).slice(0, 250)]);
      remainingContext -= neighborhood.length;
      sheets.push({ name, changes, rows, cols, neighborhood });
    }
  }
  return { sheets, structure, truncated };
}
