import { taskInspector } from './task-inspector.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { localAppURL } from './local-url.mjs';

export function technicalActivity({ request, openChat, openServer, openOutput, openChanges }) {
  const pane = taskInspector({ id: 'technical-activity', title: 'Terminals and servers', iconName: 'terminal', openChat, openOutput,
    visibleWhen: () => true, showEmpty: true });
  const servers = element('section', undefined, 'technical-servers');
  servers.setAttribute('aria-label', 'Local servers');
  const heading = element('h3', 'Local apps'), list = element('div');
  const issue = element('p', undefined, 'hint'); issue.setAttribute('role', 'status'); issue.hidden = true;
  servers.append(heading, issue, list);
  pane.element.querySelector('.task-list').before(servers, element('h3', 'Agent output'));
  const actions = element('div', undefined, 'task-links'), refresh = element('button', 'Refresh', 'quiet');
  refresh.type = 'button'; refresh.addEventListener('click', () => void load()); actions.append(refresh); pane.element.append(actions);
  if (openChanges) {
    const changes = element('button', 'Agent edits and commands', 'quiet');
    changes.type = 'button';
    changes.addEventListener('click', () => { pane.element.hidePopover(); openChanges(pane.trigger); });
    actions.prepend(changes);
  }
  let agents = [], connected = false, context, generation = 0, busy = false, refreshPending = false, timer, observed = [], checkedContext, serverKey = '';
  function visibility() {
    pane.trigger.hidden = !connected || !(agents.some(agent => agent.active) || observed.length);
    if (pane.trigger.hidden && pane.element.getAttribute('data-open') === 'true') pane.element.hidePopover();
    if (connected && observed.length) {
      timer ??= setInterval(() => { if (!document.hidden) void load(); }, 5000);
      timer.unref?.();
    } else {
      clearInterval(timer);
      timer = undefined;
    }
  }
  function render() {
    const next = JSON.stringify([observed, busy && !observed.length]);
    if (serverKey === next) { visibility(); return; }
    serverKey = next;
    list.replaceChildren();
    for (const server of observed) {
      const row = element('button', undefined, 'quiet technical-server');
      row.append(icon('globe'));
      const copy = element('span'), name = element('span', 'localhost:' + server.port);
      const detail = element('small', server.process + ' · PID ' + server.pid, 'hint');
      copy.append(name, detail); row.append(copy);
      row.type = 'button'; row.setAttribute('aria-label', 'Preview localhost:' + server.port);
      row.append(icon('external-link'));
      row.addEventListener('click', () => { pane.element.hidePopover(); openServer(server.url, pane.trigger); });
      list.append(row);
    }
    if (!observed.length) list.append(element('p', busy ? 'Checking local apps…' : 'No live local apps.', 'hint'));
    visibility();
  }
  async function load() {
    if (!connected) return;
    if (busy) { refreshPending = true; return; }
    const current = generation;
    busy = true; refresh.disabled = true;
    render();
    try {
      const value = await request();
      if (current !== generation) return;
      checkedContext = context;
      observed = (value.servers || []).flatMap(server => {
        const url = !server.internal && !server.application && localAppURL(server.url);
        return url ? [{ ...server, url }] : [];
      });
      issue.textContent = value.issue || ''; issue.hidden = !value.issue;
    } catch (error) {
      if (current === generation) { observed = []; issue.textContent = error.message; issue.hidden = false; render(); }
    } finally {
      busy = false; refresh.disabled = false;
      const again = refreshPending || current !== generation;
      refreshPending = false;
      if (current === generation) render();
      if (again && connected) void load();
    }
  }
  pane.element.addEventListener('toggle', event => {
    if (event.target !== pane.element) return;
    pane.element.setAttribute('data-open', String(event.newState === 'open'));
    if (event.newState === 'open') {
      if (pane.trigger.hidden) pane.element.hidePopover();
      else void load();
    }
  });
  function update(values = [], options = {}) {
    const changed = context !== options.context;
    if (changed || connected && options.connected === false) { context = options.context; generation++; observed = []; checkedContext = undefined; }
    agents = values || []; connected = options.connected !== false;
    pane.update(agents, { connected }); render();
    // Discover once per connection/context, then refresh while inspected. New
    // agent activity also gives a newly launched server a fresh observation.
    const signature = JSON.stringify(agents.map(agent => [agent.id, agent.active, agent.state]));
    if (connected && (checkedContext !== context || signature !== update.signature)) void load();
    update.signature = signature;
  }
  return { ...pane, update, open: () => { if (!pane.trigger.hidden) pane.open(); } };
}
