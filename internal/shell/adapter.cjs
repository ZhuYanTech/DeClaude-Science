
// The signed runtime keeps a stable bootstrap ID. Resolve real, saved routes
// for each frame without ever reading a provider credential from disk.
function profiles() {
  const file = path.join(process.env.CS_LOCAL_HOME, 'declaude-models.json');
  const info = fs.lstatSync(file, {throwIfNoEntry: false});
  if (!info) return [];
  if (!info.isFile() || info.uid !== process.getuid() || (info.mode & 0o077) ||
      info.nlink !== 1 || info.size > 1048576) throw Error('Unsafe model library');
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

function selectedEffort(state) {
  if (state.effort != null) return state.effort;
  const effort = profiles()[0]?.effort;
  return ['low', 'medium', 'high', 'max'].includes(effort) ? effort : undefined;
}

async function manage(command, endpoint = 'settings') {
  if (!/^[a-f0-9]{64}$/.test(provider) || active() !== 'http://127.0.0.1:1') throw Error('Invalid model source');
  const unix = path.join(process.env.CS_LOCAL_HOME, '.model-' + provider.slice(0, 16));
  const stat = fs.lstatSync(unix);
  if (!stat.isSocket() || stat.uid !== process.getuid() || (stat.mode & 0o077)) throw Error('Invalid socket');
  return fetch('http://localhost/' + endpoint, {
    unix, method: 'POST', redirect: 'error', signal: AbortSignal.timeout(25000),
    headers: {'Content-Type': 'application/json'}, body: JSON.stringify(command)
  });
}
module.exports.manage = manage;
