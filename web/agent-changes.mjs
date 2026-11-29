import { createHash } from 'node:crypto';
import { open, readdir } from 'node:fs/promises';
import { constants } from 'node:fs';
import { extname, join } from 'node:path';
import { inspectContent } from '../app-host/src/file-content.mjs';
import { inspectOffice } from '../app-host/src/office.mjs';
import { attachmentPreview } from './attachment-preview.mjs';
import { workbookChanges } from './workbook-changes.mjs';

const fingerprint = bytes => createHash('sha256').update(bytes).digest('hex');
const operationID = /^[0-9]{20}-[a-f0-9]{16}$/;
const indexName = /^[0-9]{20}-[a-f0-9]{16}\.index\.json$/;
const unavailable = message => Object.assign(new Error(message), { status: 409 });

async function readRecord(path) {
  const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = await file.stat();
    if (!info.isFile() || info.size > 1024 * 1024) throw unavailable('This operation exceeds the preview limit.');
    const data = await file.readFile();
    if (data.length !== info.size) throw unavailable('This operation changed while it was being read.');
    return JSON.parse(data.toString('utf8'));
  } finally { await file.close(); }
}

export async function artifactReplaySelection(host, view, ref) {
  const state = host.backend.state;
  const bundle = [...(state.messages || []).map(message => message.bundle), state.work_details?.latest_bundle]
    .find(value => value?.Path === ref.bundle);
  const revision = view.versions?.find(version => version.id === view.revision)?.hash;
  if (!bundle?.RunID || !revision) return;
  const { operations } = await agentChanges(host);
  for (const operation of operations.toReversed()) {
    if (operation.run !== bundle.RunID || operation.scope !== 'Staged output' || operation.state !== 'committed') continue;
    const change = operation.resources?.find(item => item.path === ref.path && item.after === revision);
    if (change) return { id: operation.id, ...change };
  }
}

export async function agentChanges(host, { id, path } = {}) {
  const owner = host.backend, conversation = owner.state?.conversation_id;
  if (!conversation) return { operations: [] };
  const sameOwner = () => owner === host.backend && conversation === owner.state?.conversation_id && !host.sessions.switching;
  const directory = join(host.backendStateRoot, 'hot-cross-buns', 'agent-changes', fingerprint(conversation));
  const current = () => {
    if (!sameOwner()) throw unavailable('The conversation changed.');
  };
  if (id === undefined && path === undefined) {
    const files = await readdir(directory).catch(error => { if (error.code === 'ENOENT') return []; throw error; });
    const operations = [];
    for (const name of files.filter(name => indexName.test(name)).sort().slice(-64)) {
      try {
        const operation = await readRecord(join(directory, name));
        if (name === operation.id + '.index.json') operations.push(operation);
      } catch (error) { if (error.code !== 'ENOENT') throw error; }
    }
    current();
    return { operations };
  }
  if (typeof id !== 'string' || !operationID.test(id) || path !== undefined && (typeof path !== 'string' || Buffer.byteLength(path) > 4096)) throw unavailable('Choose a recorded operation.');
  const operation = await readRecord(join(directory, id + '.json')).catch(error => {
    if (error.code === 'ENOENT') throw unavailable('This operation has left the activity history.');
    throw error;
  });
  current();
  if (operation.id !== id) throw unavailable('This operation could not be verified.');
  if (path === undefined) {
    return { ...operation, changes: undefined };
  }
  const change = operation.state === 'committed' && operation.changes?.find(item => item.path === path);
  if (!change) throw unavailable('There is no committed revision for that file.');
  const start = revision(change.before), end = revision(change.after);
  const extension = extname(path).toLowerCase();
  if (extension === '.xlsx') {
    const sheets = bytes => bytes ? inspectOffice("xlsx", bytes, { changeMetadata: true }).sheets : [];
    return { kind: 'workbook', ...workbookChanges(sheets(start), sheets(end)), before: change.before?.sha256, after: change.after?.sha256 };
  }
  const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
  const text = bytes => {
    if (!bytes) return '';
    if (extension === '.docx') {
      const view = attachmentPreview(inspectContent(path, bytes));
      if (view.kind !== 'text' || view.truncated) throw unavailable('The document exceeds the replay limit.');
      return view.text;
    }
    return decoder.decode(bytes);
  };
  return { kind: 'text', oldText: text(start), newText: text(end), extracted: extension === '.docx',
    before: change.before?.sha256, after: change.after?.sha256 };
}

function revision(value) {
  if (!value) return null;
  if (typeof value.data !== 'string' || !/^[a-f0-9]{64}$/.test(value.sha256)) throw unavailable('This revision could not be verified.');
  const data = Buffer.from(value.data, 'base64');
  if (fingerprint(data) !== value.sha256) throw unavailable('This revision could not be verified.');
  return data;
}
