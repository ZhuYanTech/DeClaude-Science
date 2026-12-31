// Runs only inside the disposable local workspace process. All provider
// credentials and outbound model traffic stay in the desktop application.
const {AsyncLocalStorage} = require('node:async_hooks');
const fs = require('node:fs');
const path = require('node:path');
const frame = new AsyncLocalStorage();
const socket = process.env.DCS_SOCKET;
const home = process.env.DCS_HOME;
const fallback = {id: 'declaude-unconfigured', name: 'Configure a model in Settings'};
const levels = ['low', 'medium', 'high', 'max'];
// The model selector reads these built-in labels from the local catalog.
// Keep profile names, model IDs and the wire values of effort unchanged.
let modelLabels = {};
function useLanguage(language) {
  const code = language.preference === 'system' ? language.system : language.preference;
  modelLabels = module.exports.labels[code];
  fallback.name = modelLabels.unconfigured;
}

function profiles() {
  const file = path.join(home, 'declaude-models.json');
  const stat = fs.lstatSync(file, {throwIfNoEntry: false});
  if (!stat) return [fallback];
  if (!stat.isFile() || stat.nlink !== 1 || stat.uid !== process.getuid() ||
      stat.size > 1048576 || (stat.mode & 0o077)) throw Error('Unsafe model library');
  const saved = JSON.parse(fs.readFileSync(file, 'utf8'));
  return saved.length ? saved : [fallback];
}

function checkSocket() {
  const stat = fs.lstatSync(socket);
  if (stat.uid !== process.getuid() || !stat.isSocket() || (stat.mode & 0o077)) throw Error('Invalid desktop connection');
}

function post(endpoint, data, signal) {
  checkSocket();
  return fetch('http://localhost/' + endpoint, {
    unix: socket, method: 'POST', body: JSON.stringify(data), signal,
    headers: {'Content-Type': 'application/json'}, redirect: 'error'
  });
}

function connect(factory) {
  return factory({
    baseURL: 'http://localhost', timeout: 300000, maxRetries: 0, apiKey: null, authToken: null,
    defaultHeaders: {Authorization: null, 'X-Api-Key': null},
    async fetch(input, init) {
      const req = new Request(input, init);
      const url = new URL(req.url);
      const permitted = ['/v1/models', '/v1/messages', '/v1/messages/count_tokens'];
      if (url.origin !== 'http://localhost' || !permitted.includes(url.pathname)) throw Error('Unexpected provider operation');
      checkSocket();
      const endpoint = 'http://localhost' + url.pathname;
      if (url.pathname === '/v1/models') return fetch(endpoint, {unix: socket, redirect: 'error', signal: req.signal});
      const data = await req.json();
      const entries = profiles();
      const id = frame.getStore() || entries[0].id;
      const selected = entries.find(p => p.id === id);
      if (!selected?.model) throw Error(modelLabels.choose);
      data.model = selected.model;
      return fetch(endpoint, {
        unix: socket, method: 'POST', signal: req.signal, redirect: 'error',
        body: JSON.stringify(data),
        headers: {'Content-Type': 'application/json', 'X-DeClaude-Route': selected.id}
      });
    }
  });
}

const effortFile = path.join(home, 'declaude-effort.json');
function effort() {
  let value;
  try { value = JSON.parse(fs.readFileSync(effortFile, 'utf8')); }
  catch (err) { if (err.code !== 'ENOENT') throw err; }
  value = value ?? profiles()[0].effort;
  return levels.includes(value) ? value : undefined;
}
function list() {
  const thinking = {type: 'effort', effort_options: levels.map(id => ({id, name: modelLabels[id], label: modelLabels[id]}))};
  const entries = profiles().map(({id, name, model}) => ({id, name: name || model}));
  const state = {id: 'declaude', model: entries[0].id};
  const level = effort();
  if (level) state.thinking = {type: 'effort', effort: level};
  return {
    models: {anthropic: entries}, default_model_id: state.model,
    default_effort: level, selection_source: 'declaude', model_list_source: 'selector',
    model_selector: {state, catalog: {id: state.id, models: entries.map(row =>
      ({...row, label: row.name, section: 'main', thinking}))}}
  };
}
async function select({model, effort: level}) {
  if (level != null && !levels.includes(level)) throw Error('Unsupported reasoning effort');
  if (model && model !== fallback.id) {
    const result = await post('settings', {action: 'prefer', profile: {id: model}});
    if (!result.ok) throw Error('No such profile');
  }
  if (level !== undefined) {
    const file = effortFile + '.' + process.pid;
    fs.writeFileSync(file, JSON.stringify(level), {mode: 0o600, flag: 'wx'});
    fs.renameSync(file, effortFile);
  }
  const {models, model_list_source, ...selection} = list();
  return selection;
}
module.exports = {useLanguage, connect, list, select, post, effort, model: () => profiles()[0].id,
  withModel: (id, callback) => frame.run(id || profiles()[0].id, callback)};
