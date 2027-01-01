// Run before the first application module, including its static label tables.
const catalogs = __CATALOGS__;
let language = __LANGUAGE__;
globalThis.dcsT = (key, params) => {
  const table = catalogs[document.documentElement.lang];
  const text = table && Object.hasOwn(table, key) ? table[key] : key;
  return params ? text.replace(/\{(\w+)\}/g, (match, name) => params[name] ?? match) : text;
};

// Use template source as the key. Values may contain filenames, braces,
// model names or user text. Substitute them once, without translating them.
globalThis.dcsTemplate = (parts, ...values) => {
  const key = parts.raw.reduce((text, part, i) => text + '{' + (i - 1) + '}' + part);
  return dcsT(key, values.map(String));
};

globalThis.dcsCount = (number, unit) => {
  const n = number.toLocaleString();
  const key = '{n} ' + unit;
  if (document.documentElement.lang === 'zh-Hans' && Object.hasOwn(catalogs['zh-Hans'], key)) {
    return dcsT(key, {n});
  }
  return n + ' ' + unit + (number === 1 ? '' : 's');
};

globalThis.dcsSettings = async function dcsSettings(command, section = 'models') {
  const token = document.cookie.match(/(?:^|;\s*)operon_csrf=([^;]*)/);
  if (!token) throw Error(dcsT('Reopen this workspace to restore your session.'));
  const response = await fetch('/api/preferences/declaude-' + section, {
    method: 'POST', credentials: 'same-origin', mode: 'same-origin', redirect: 'error', cache: 'no-store',
    headers: {'Content-Type': 'application/json', 'X-Operon-Csrf': decodeURIComponent(token[1])},
    body: JSON.stringify(command)
  });
  const data = await response.json();
  if (!response.ok) throw Error(dcsT(typeof data.detail === 'string' ? data.detail : 'Could not update settings.'));
  return data;
};

try {
  language = await dcsSettings({action: 'status'}, 'language');
} catch {
  // The startup preference still works if the settings bridge is down.
}
globalThis.dcsLanguage = Object.freeze(language);
document.documentElement.lang = language.preference === 'system' ? language.system : language.preference;
const step = document.getElementById('dcs-step');
if (step) step.textContent = dcsT('Loading projects…');
await import('./index-hy9frvzd.js');
