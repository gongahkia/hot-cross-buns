import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { localAppURL } from './local-url.mjs';
import { previewContent } from './attachments.mjs';
import { agentActivityPanel } from './agent-activity.mjs';
import { recordedEdit } from './edit-replay.mjs';

export function localBrowser({ inspect } = {}) {
  const root = element('aside', undefined, 'local-browser'); root.hidden = true; root.setAttribute('aria-label', 'Files, terminals and apps');
  const tabs = element('div', undefined, 'browser-tabs'); tabs.setAttribute('role', 'tablist'); tabs.setAttribute('aria-label', 'Files, terminals and apps');
  const announcement = element('span', '', 'sr-only'); announcement.setAttribute('role', 'status');
  const toolbar = element('div', undefined, 'browser-toolbar');
  const address = element('input'); address.type = 'url'; address.setAttribute('aria-label', 'Local app address'); address.readOnly = true;
  function tool(label, name, action) { const node = element('button', undefined, 'quiet icon-button'); node.type = 'button'; node.title = label; node.setAttribute('aria-label', label); node.append(icon(name)); node.addEventListener('click', action); return node; }
  const external = element('a', undefined, 'quiet icon-button'); external.target = '_blank'; external.rel = 'noopener noreferrer'; external.title = 'Open in browser'; external.setAttribute('aria-label', 'Open in browser'); external.append(icon('external-link'));
  const frames = element('div', undefined, 'browser-frames');
  const reload = tool('Reload local app', 'refresh-cw', () => { const tab = entries.find(item => item.id === selected); if (tab) void load(tab); });
  const download = tool('Download file', 'download', () => { const tab = entries.find(item => item.id === selected); if (tab?.download) tab.download(); });
  toolbar.append(reload, address, external, download, tool('Close current tab', 'x', () => remove(selected))); root.append(tabs, toolbar, frames, announcement);
  let entries = [], selected, counter = 0, origin, dragging;
  function select(id) {
    selected = id;
    for (const entry of entries) {
      const active = entry.id === id;
      if (entry.active !== active) {
        entry.active = active;
        if (active) entry.resume?.();
        else entry.suspend?.();
      }
      entry.button.setAttribute('aria-selected', String(active)); entry.button.tabIndex = active ? 0 : -1; entry.panel.hidden = !active;
      if (active) {
        const app = entry.kind === 'app'; address.value = app ? entry.url : entry.title;
        address.type = app ? 'url' : 'text'; address.setAttribute('aria-label', app ? 'Local app address' : entry.kind === 'terminal' ? 'Terminal name' : 'File name');
        external.hidden = !app; if (app) external.href = entry.url; else external.removeAttribute('href');
        download.hidden = !entry.download;
        reload.hidden = entry.kind === 'terminal' || entry.kind === 'activity'; reload.title = app ? 'Reload local app' : 'Reload file'; reload.setAttribute('aria-label', reload.title);
      }
    }
  }
  function remove(id) {
    const index = entries.findIndex(entry => entry.id === id); if (index < 0) return;
    const [entry] = entries.splice(index, 1); entry.suspend?.(); entry.row.remove(); entry.panel.remove();
    if (!entries.length) { close(true); return; }
    if (selected === id) select(entries[Math.min(index, entries.length - 1)].id);
    entries.find(item => item.id === selected)?.button.focus();
  }
  function close(restoreFocus = false) {
    endDrag();
    for (const entry of entries) { entry.suspend?.(); entry.panel.remove(); } entries = []; tabs.replaceChildren(); root.hidden = true; document.body.classList.remove('local-browser-open');
    if (restoreFocus) {
      const target = origin?.isConnected && !origin.closest('dialog:not([open]), [hidden]') ? origin : document.getElementById('message');
      target?.focus({preventScroll:true});
    }
    origin = undefined;
  }
  function closeFiles() { for (const entry of [...entries]) if (entry.kind === 'file') remove(entry.id); }
  function reorder(id, destination) {
    const index = entries.findIndex(entry => entry.id === id);
    if (index < 0) return;
    const next = Math.max(0, Math.min(entries.length - 1, destination));
    if (index === next) return;
    const [entry] = entries.splice(index, 1); entries.splice(next, 0, entry);
    // Move only tab labels. Moving an iframe's DOM node reloads its app.
    for (const item of entries) tabs.append(item.row);
    announcement.textContent = entry.title + ', tab ' + (next + 1) + ' of ' + entries.length;
  }
  function endDrag() { dragging = undefined; for (const entry of entries) entry.row.classList.remove('tab-dragging', 'tab-drop-before', 'tab-drop-after'); }
  function add(title, key, kind) {
    const id = 'preview-' + ++counter, row = element('div', undefined, 'browser-tab');
    const button = element('button', title, 'quiet'); button.type = 'button'; button.id = id + '-tab'; button.setAttribute('role', 'tab'); button.setAttribute('aria-controls', id); button.title = title + ' · Drag to reorder, or use Alt+Shift+Arrow keys'; button.draggable = true;
    const panel = element('section', undefined, 'browser-panel'); panel.id = id; panel.setAttribute('role', 'tabpanel'); panel.setAttribute('aria-labelledby', button.id);
    button.addEventListener('click', () => select(id));
    button.addEventListener('keydown', event => {
      if (event.key === 'Delete') { event.preventDefault(); remove(id); return; }
      if (!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)) return;
      event.preventDefault(); const at = entries.findIndex(item => item.id === id);
      if (event.altKey && event.shiftKey) { reorder(id, event.key === 'Home' ? 0 : event.key === 'End' ? entries.length - 1 : at + (event.key === 'ArrowLeft' ? -1 : 1)); button.focus({preventScroll:true}); button.scrollIntoView?.({block:'nearest',inline:'nearest'}); return; }
      const next = event.key === 'Home' ? 0 : event.key === 'End' ? entries.length - 1 : (at + (event.key === 'ArrowLeft' ? -1 : 1) + entries.length) % entries.length;
      select(entries[next].id); entries[next].button.focus();
    });
    button.addEventListener('dragstart', event => { dragging = id; row.classList.add('tab-dragging'); if (event.dataTransfer) { event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', id); } });
    button.addEventListener('dragend', endDrag);
    row.addEventListener('dragover', event => {
      if (!dragging || dragging === id) return;
      event.preventDefault(); if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
      const before = event.clientX < row.getBoundingClientRect().left + row.getBoundingClientRect().width / 2;
      row.classList.toggle('tab-drop-before', before); row.classList.toggle('tab-drop-after', !before);
    });
    row.addEventListener('dragleave', () => row.classList.remove('tab-drop-before', 'tab-drop-after'));
    row.addEventListener('drop', event => {
      if (!dragging) return; event.preventDefault();
      if (dragging === id) { endDrag(); return; }
      const from = entries.findIndex(item => item.id === dragging), target = entries.findIndex(item => item.id === id);
      const after = event.clientX >= row.getBoundingClientRect().left + row.getBoundingClientRect().width / 2;
      reorder(dragging, target + Number(after) - Number(from < target)); endDrag();
    });
    row.append(button, tool('Close ' + title, 'x', () => remove(id))); tabs.append(row); frames.append(panel);
    const entry = { id, title, key, kind, row, button, panel, page: 1 }; entries.push(entry); return entry;
  }
  function reveal(entry, trigger, focus = true) {
    origin = trigger;
    root.hidden = false; document.body.classList.add('local-browser-open'); select(entry.id);
    if (focus) entry.button.focus({preventScroll:true});
  }
  function notice(entry, message, loading = false) {
    const status = element('div', undefined, 'browser-notice'); status.setAttribute('role', loading ? 'status' : 'alert');
    status.append(icon(loading ? 'loader-circle' : 'globe'), element('p', message));
    if (!loading) {
      const link = element('a', 'Open in browser'); link.href = entry.url; link.target = '_blank'; link.rel = 'noopener noreferrer'; status.append(link);
    }
    entry.panel.replaceChildren(status);
  }
  function mount(entry) {
    const frame = element('iframe'); frame.title = 'Local app · ' + new URL(entry.url).host;
    frame.setAttribute('sandbox', 'allow-scripts allow-same-origin allow-forms allow-downloads'); frame.referrerPolicy = 'no-referrer';
    frame.addEventListener('error', () => { if (entry.panel.contains(frame)) notice(entry, 'This app could not load in the preview. Try reloading, or open it in your browser.'); });
    frame.src = entry.url; entry.panel.replaceChildren(frame);
  }
  async function load(entry, focusSheet = false) {
    const generation = entry.generation = (entry.generation || 0) + 1;
    if (entry.kind === 'file') {
      entry.suspend?.();
      entry.panel.setAttribute('aria-busy', 'true');
      entry.panel.replaceChildren(element('p', 'Loading preview…', 'hint'));
      try {
        const view = await entry.load(entry.page);
        if (!entries.includes(entry) || entry.generation !== generation) return;
        const tools = element('div', undefined, 'preview-actions');
        if (view.kind === 'pdf') {
          entry.page = view.page;
          const previous = tool('Previous page', 'chevron-left', () => { entry.page--; void load(entry); });
          const next = tool('Next page', 'chevron-right', () => { entry.page++; void load(entry); });
          previous.disabled = entry.page <= 1; next.disabled = entry.page >= view.pages;
          tools.append(previous, element('span', 'Page ' + entry.page + ' of ' + view.pages, 'hint'), next);
        }
        if (view.kind === 'table' && view.sheets?.length) {
          entry.page = view.page;
          const select = element('select', undefined, 'workbook-sheet-picker');
          select.setAttribute('aria-label', 'Workbook sheet');
          view.sheets.forEach((name, index) => {
            const option = element('option', name);
            option.value = String(index + 1);
            select.append(option);
          });
          select.value = String(entry.page);
          select.addEventListener('change', () => {
            entry.page = Number(select.value);
            void load(entry, true);
          });
          tools.append(select);
          if (focusSheet) queueMicrotask(() => {
            if (entry.id === selected) select.focus({ preventScroll: true });
          });
        }
        if (entry.edit && view.kind === 'text' && view.editable !== false && !view.truncated) {
          const edit = element('button', 'Open in Canvas', 'quiet'); edit.type = 'button'; edit.onclick = () => entry.edit(view); tools.append(edit);
        }
        const original = entry.prepare ? entry.prepare(view) : previewContent(view);
        entry.panel.replaceChildren(tools, original);
        if (view.replay && entry.readReplay && !entry.prepare) {
          const play = element('button', 'Replay edits', 'quiet'); play.type = 'button';
          tools.append(play);
          play.onclick = () => {
            if (entry.suspend) { entry.suspend(); return; }
            const panel = element('div', undefined, 'agent-edit-preview'); original.hidden = true;
            play.textContent = 'Show file';
            original.after(panel);
            let stop;
            const cancel = () => {
              stop?.(); panel.remove(); original.hidden = false; play.textContent = 'Replay edits'; entry.suspend = undefined;
            };
            entry.suspend = cancel;
            const valid = () => entry.id === selected && entry.generation === generation && entry.suspend === cancel;
            void entry.readReplay(view.replay).then(replay => {
              if (!valid()) return;
              if (replay.before !== view.replay.before || replay.after !== view.replay.after) throw new Error('The recorded revision changed. Reload this file.');
              stop = recordedEdit(panel, replay, { valid, motion: window.matchMedia?.('(prefers-reduced-motion: reduce)') });
            }).catch(error => {
              if (valid()) panel.append(element('p', error.message || 'Could not load this edit.', 'issue'));
            });
          };
        }
      } catch (error) {
        if (!entries.includes(entry) || entry.generation !== generation) return;
        const message = element('p', error.message || 'The file could not be loaded. Reload to try again.', 'issue'); message.setAttribute('role', 'alert'); entry.panel.replaceChildren(message);
      } finally { if (entry.generation === generation) entry.panel.removeAttribute('aria-busy'); }
      return;
    }
    if (!inspect) { mount(entry); return; }
    notice(entry, 'Checking local app…', true);
    try {
      const result = await inspect(entry.url);
      if (!entries.includes(entry) || entry.generation !== generation) return;
      if (result.state === 'ready') mount(entry);
      else notice(entry, result.message || 'This app cannot be previewed. Open it in your browser to continue.');
    } catch (error) {
      if (entries.includes(entry) && entry.generation === generation) notice(entry, error.message || 'The app preview could not be checked. Try reloading.');
    }
  }
  function open(value, trigger) {
    const url = localAppURL(value); if (!url) return false;
    document.dispatchEvent(new window.Event('local-app-preview-open'));
    let entry = entries.find(item => item.kind === 'app' && item.url === url);
    if (!entry) {
      entry = add(new URL(url).host, url, 'app'); entry.url = url; void load(entry);
    }
    reveal(entry, trigger); return true;
  }
  function openFile({ key, name, load: read, download, edit, prepare, readReplay, context, trigger, focus = true }) {
    document.dispatchEvent(new window.Event('local-file-preview-open'));
    let entry = entries.find(item => item.kind === 'file' && item.key === key);
    if (!entry) entry = add(name, key, 'file');
    Object.assign(entry, { load: read, download, edit, prepare, readReplay, context }); entry.panel.classList.add('browser-file');
    void load(entry); reveal(entry, trigger, focus);
  }
  function renderTerminal(entry, task, connected = true) {
    entry.task = task;
    const status = !connected ? 'Connection lost · Showing last received output' : task ? (task.engine || 'Agent') + ' · ' + (task.state || 'Waiting') : 'No longer in live activity · Showing last received output';
    entry.status.textContent = status;
    if (!task) return;
    entry.assignment.textContent = task.assignment || ''; entry.assignment.hidden = !task.assignment;
    entry.error.textContent = task.error || ''; entry.error.hidden = !task.error;
    const text = task.output || 'Waiting for agent output…';
    if (entry.log.textContent !== text) {
      const following = entry.panel.scrollHeight - entry.panel.scrollTop - entry.panel.clientHeight < 32;
      entry.log.textContent = text;
      if (following) entry.panel.scrollTop = entry.panel.scrollHeight;
    }
  }
  function terminalStart(task) { return task.started_at && !task.started_at.startsWith('0001-') ? task.started_at : ''; }
  function terminalKey(task, context) { return JSON.stringify([context, task.id, terminalStart(task)]); }
  function openTerminal(task, { context, trigger } = {}) {
    document.dispatchEvent(new window.Event('terminal-preview-open'));
    const key = terminalKey(task, context);
    let entry = entries.find(item => item.kind === 'terminal' && item.key === key);
    if (!entry) {
      entry = add((task.engine || task.title || 'Agent') + ' output', key, 'terminal'); entry.context = context; entry.taskID = task.id; entry.started = terminalStart(task);
      entry.panel.classList.add('browser-terminal');
      entry.status = element('p', '', 'hint'); entry.status.setAttribute('role', 'status');
      entry.assignment = element('p', '', 'hint'); entry.error = element('p', '', 'issue'); entry.log = element('pre', '', 'terminal-output');
      entry.panel.append(entry.status, entry.assignment, entry.error, entry.log);
    }
    renderTerminal(entry, task); reveal(entry, trigger);
    return entry;
  }
  function openActivity({ context, trigger, request }) {
    document.dispatchEvent(new window.Event('terminal-preview-open'));
    let entry = entries.find(item => item.kind === 'activity' && item.context === context);
    if (!entry) {
      entry = add('Agent activity', context, 'activity');
      entry.context = context;
      entry.panel.classList.add('browser-file', 'agent-activity');
      const activity = agentActivityPanel(entry.panel, {
        request, motion: window.matchMedia?.('(prefers-reduced-motion: reduce)'),
        openCommand: (operation, origin) => openCommand(operation, { context, request, trigger: origin }),
      });
      entry.resume = activity.activate;
      entry.suspend = activity.deactivate;
    }
    reveal(entry, trigger);
  }
  function openCommand(operation, { context, request, trigger }) {
    const task = { id: operation.id, engine: operation.command.argv?.[0], state: operation.state,
      assignment: operation.scope + ' · ' + operation.agent, output: 'Loading command output…' };
    const existing = entries.find(item => item.kind === 'terminal' && item.key === terminalKey(task, context));
    if (existing) { reveal(existing, trigger); return; }
    const entry = openTerminal(task, { context, trigger });
    entry.command = true;
    let token = 0, timer, pending = false;
    entry.suspend = () => { token++; pending = false; clearInterval(timer); };
    entry.resume = () => {
      const current = ++token;
      async function refresh() {
        if (pending) return;
        pending = true;
        try {
          const value = await request({ id: operation.id });
          if (current !== token || !entry.active) return;
          const command = value.command;
          if (!command) return;
          const state = [value.state, command.exit_code === undefined ? '' : 'exit ' + command.exit_code,
            command.timed_out ? 'deadline exceeded' : '', command.truncated ? 'output truncated' : ''].filter(Boolean).join(' · ');
          renderTerminal(entry, { ...task, state, error: value.error, output: command.output ||
            (['proposed', 'executing'].includes(value.state) ? 'Waiting for command output…' : 'No command output.') });
          if (!['proposed', 'executing'].includes(value.state)) clearInterval(timer);
        } catch (error) {
          if (current === token) {
            entry.status.textContent = error.message || 'Command output is unavailable';
            clearInterval(timer);
          }
        } finally { if (current === token) pending = false; }
      }
      timer = setInterval(refresh, 650);
      void refresh();
    };
    entry.resume();
  }
  function updateTerminals(tasks = [], { context, connected = true } = {}) {
    for (const entry of [...entries]) if (entry.kind === 'terminal' || entry.kind === 'activity' || entry.kind === 'file' && entry.context) {
      if (entry.context !== context) { remove(entry.id); continue; }
      if (entry.command || entry.kind !== 'terminal') continue;
      const task = tasks.find(task => terminalKey(task, context) === entry.key || !entry.started && task.id === entry.taskID);
      if (task && !entry.started) { entry.started = terminalStart(task); entry.key = terminalKey(task, context); }
      renderTerminal(entry, task, connected);
    }
  }
  root.addEventListener('keydown', event => { if (event.key === 'Escape') { event.stopPropagation(); remove(selected); } });
  window.addEventListener('blur', endDrag);
  return {element:root, open, openFile, openTerminal, openActivity, updateTerminals, closeFiles, close};
}
