// Appended to the pinned ControlPanelModal module. e/o are its JSX runtime
// and React. me, W, O and et are its section, setting row, button and select.
function DCSLanguage() {
  const {preference, system} = dcsLanguage;
  const [value, choose] = o.useState(preference);
  const [pending, setPending] = o.useState(false);
  const [error, setError] = o.useState('');
  async function apply() {
    setPending(true);
    try {
      await dcsSettings({action: 'set', preference: value}, 'language');
      location.reload();
    } catch (err) {
      setError(err.message);
      setPending(false);
    }
  }
  return e.jsx(me, {title: 'Language', children: e.jsx(W, {
    label: 'Display language',
    description: value === preference ? dcsT('Your system uses {language}.', {
      language: system === 'zh-Hans' ? dcsT('Simplified Chinese') : dcsT('English language')
    }) : dcsT('Save your work before reloading the workspace.'),
    control: e.jsx(et, {
      'aria-label': 'Display language', searchable: false, fullWidth: false, disabled: pending,
      items: [{value: 'system', label: 'Follow system'}, {value: 'en', label: 'English'},
        {value: 'zh-Hans', label: '简体中文'}],
      value, onChange: next => {choose(next); setError('');}
    }),
    below: value !== preference && e.jsxs('div', {
      className: 'flex flex-wrap items-center justify-end gap-2', children: [
        error && e.jsx('span', {role: 'alert', className: 'text-danger', children: error}),
        e.jsx(O, {variant: 'ghost', disabled: pending, onClick: () => choose(preference), children: 'Cancel'}),
        e.jsx(O, {variant: 'primary', disabled: pending, onClick: apply, children: 'Apply and reload'})
      ]})
  })});
}

function Ci() {
  const [state, setState] = o.useState(null);
  const [pending, setPending] = o.useState(false);
  const [error, setError] = o.useState('');
  const phase = state?.phase;
  const busy = ['checking', 'installing', 'restarting'].includes(phase);
  const available = phase === 'available';
  const version = state?.latest || '__VERSION__';
  const messages = {
    checking: dcsT('Checking npm for updates…'),
    current: dcsT('You’re up to date.'),
    available: dcsT('DeClaude Science v{version} is available.', {version}),
    installing: dcsT('Downloading and verifying v{version}…', {version}),
    restarting: dcsT('Restarting DeClaude Science…')
  };
  async function run(action, extra = {}) {
    setPending(true);
    setError('');
    try {
      setState(await dcsSettings({action, ...extra}, 'updates'));
    } catch (err) {
      setError(err.message);
    } finally {
      setPending(false);
    }
  }
  o.useEffect(() => { run('status'); }, []);
  o.useEffect(() => {
    if (busy && !pending && !error) {
      const timer = setTimeout(() => run('status'), 800);
      return () => clearTimeout(timer);
    }
  }, [state, pending, error]);

  const label = dcsT('Automatic updates');
  const issue = error || state?.error;
  return e.jsx(me, {
    title: 'About', id: 'settings-version-section',
    children: e.jsxs('div', {
      'data-testid': 'settings-version-section',
      children: [
        e.jsx(W, {
          label: 'DeClaude Science v__VERSION__',
          description: e.jsxs('div', {children: [
            e.jsx('div', {children: 'A workbench for researchers, powered by Claude Science 0.1.76. Open a local workspace without signing in, connect custom models, switch to Chinese, and extend your workflow with scientific viewers and other tools.'}),
            e.jsx('div', {children: 'Claude Science 0.1.76 · 806773b6 · Local workspace'}),
            e.jsx('a', {href: 'https://github.com/ZhuYanTech/DeClaude-Science/releases/tag/v' + version,
              rel: 'noopener noreferrer', target: '_blank', style: {textDecoration: 'underline'},
              children: dcsT('Release notes for v{version}', {version})}),
            e.jsx('div', {role: 'status', 'aria-live': 'polite', children: issue ? dcsT(issue) : messages[phase]})
          ]}),
          control: e.jsx(O, {variant: available ? 'primary' : 'secondary', disabled: pending || (busy && !error),
            'data-testid': 'settings-check-updates',
            onClick: () => error ? run('status') : available ? run('install', {version}) : run('check'),
            children: error ? 'Retry' : available ? 'Update and restart' : phase === 'checking' ? 'Checking…' :
              busy ? 'Updating…' : 'Check for updates'})
        }),
        e.jsx(W, {
          label, description: 'On launch, install new versions from npm and restart automatically.',
          control: e.jsx(Ce, {checked: !!state?.auto, disabled: !state || pending || busy,
            'aria-label': label, 'data-testid': 'declaude-auto-updates',
            onCheckedChange: enabled => run('auto', {enabled})})
        })
      ]
    })
  });
}

// The detected catalogs are suggestions. Only an explicit selection saves
// a route. Never silently substitute a missing model in an existing profile.
function dcsPick(profile, rows) {
  const found = rows.find(m => m.ID === profile.model);
  if (!found && profile.id) return profile;
  const model = found || rows.find(m => m.Default) || rows[0];
  if (!model) return profile;
  const effort = model.Efforts?.includes(profile.effort) ? profile.effort : model.DefaultEffort || '';
  return {...profile, model: model.ID, effort};
}

function DCSModels({refresh, preferred}) {
  const {jsx, jsxs} = e;
  const protocols = ['OpenAI Chat Completions', 'OpenAI Responses', 'Anthropic Messages'];
  const [items, setItems] = o.useState([]);
  const [entry, setDraft] = o.useState(null);
  const [detected, setDetected] = o.useState({});
  const [choices, setChoices] = o.useState({});
  const [key, setKey] = o.useState('');
  const [clearKey, setClear] = o.useState(false);
  const [manual, setResult] = o.useState(null);
  const [busy, setBusy] = o.useState('');
  const [error, setError] = o.useState('');
  const [removing, setRemoving] = o.useState('');
  const [notice, setNotice] = o.useState('');
  const subscription = entry?.protocol === 'ChatGPT';
  const gateway = entry?.protocol === 'Magpie';
  const saved = items.find(p => p.id === entry?.id);
  const source = detected[entry?.protocol];
  // Read a late response only while this form is still using its original source.
  const useDetected = subscription || (gateway && !key && !clearKey && !saved?.keyRequired &&
    (!entry.base || entry.base === source?.base));
  const result = manual || (useDetected ? source : null);
  const rows = result?.catalog?.Models || [];
  const draft = gateway || subscription
    ? dcsPick({...entry, base: entry.base || (!clearKey && source?.base) || ''}, rows) : entry;
  const pick = rows.find(row => row.ID === draft?.model);
  const active = items.find(p => p.id === preferred);
  const ordered = active ? [active, ...items.filter(p => p !== active)] : items;
  const builtins = ['Magpie', 'ChatGPT'];

  function edit(item) {
    if (item) {
      const {hasKey, ...profile} = item;
      setDraft(profile);
    } else setDraft(null);
    setKey(''); setClear(false); setError(''); setResult(null); setRemoving(''); setNotice('');
  }
  function start(protocol) {
    edit({name: '', base: '', auth: '', model: '', effort: '', protocol});
  }
  function change(patch) {
    setError(''); setNotice('');
    if (['base', 'auth', 'protocol'].some(field => field in patch)) {
      setKey(''); setClear(true); setResult(null);
    }
    setDraft({...draft, ...patch});
  }

  async function detect(protocol, force = false) {
    if (force) setDetected(prev => ({...prev, [protocol]: null}));
    let data;
    try {
      data = await dcsSettings({action: force ? 'discover' : 'source', profile: {protocol}});
    } catch (err) {
      data = {problem: err.message || dcsT('Could not check this source.')};
    }
    setDetected(prev => ({...prev, [protocol]: data}));
    return data;
  }

  async function run(action, profile = {}, prefer = false) {
    if (busy) return;
    if (action === 'test') setResult(null);
    setBusy(action); setError(''); setNotice('');
    try {
      const credential = action === 'test' || action === 'save' ? {key, clearKey} : {};
      if (action === 'discover' || (action === 'test' && subscription)) {
        const data = await detect(profile.protocol, true);
        if (gateway && data.base) {
          setKey(''); setClear(true); setResult(data);
          setDraft({...draft, base: data.base});
        }
        if (data.problem && gateway && !data.base) {setResult(null); setError(dcsT(data.problem));}
        return;
      }
      const data = await dcsSettings({action, profile, prefer, ...credential});
      if (action === 'test') {
        if (!draft.model || gateway) setDraft(dcsPick(draft, data.catalog.Models));
        setResult(data);
      } else {
        edit(null); setItems(data.items);
        if (action !== 'list') {
          setNotice(action === 'delete' ? dcsT('Model removed.') : action === 'prefer' || prefer ? dcsT('Preferred model updated.') : dcsT('Model saved.'));
          await refresh?.();
        }
      }
    } catch (err) {
      setError(err.message || dcsT('The model service is unavailable.'));
    } finally { setBusy(''); }
  }
  o.useEffect(() => {
    void run('list');
    for (const protocol of builtins) void detect(protocol);
  }, []);

  function button(text, action, variant = 'secondary', disabled = false, icon) {
    return jsx(O, {type: 'button', variant, size: 'sm', icon, onClick: action,
      disabled: !!busy || disabled, children: dcsT(text)}, text);
  }
  function group(children) {
    return jsx('div', {className: 'flex flex-wrap items-center gap-2', children});
  }
  function row(label, control, description) {
    return jsx(W, {label: dcsT(label), control, description}, label);
  }
  function input(label, value, update, placeholder, type = 'text') {
    return jsx('input', {value, placeholder, type, disabled: !!busy, spellCheck: false,
      autoComplete: type === 'password' ? 'new-password' : 'off', 'aria-label': dcsT(label),
      className: 'min-w-0 rounded-md border border-alpha-2 bg-surface-1 px-3 py-2 text-body text-primary',
      style: {width: 'min(19rem, 47vw)'}, onChange: event => update(event.target.value)});
  }
  function select(label, choices, value, onChange) {
    return jsx('div', {style: {maxWidth: 'min(19rem, 47vw)', minWidth: 0}, children: jsx(et, {
      'aria-label': dcsT(label), searchable: choices.length > 8, fullWidth: false, value, disabled: !!busy,
      items: choices.map(x => typeof x === 'string' ? {value: x, label: x} : x), onChange
    })}, label);
  }

  function editor() {
    const sources = ['Custom API', ...builtins];
    const source = subscription || gateway ? draft.protocol : sources[0];
    const hasKey = saved?.hasKey && !clearKey;
    const limited = subscription || gateway;
    const test = subscription ? dcsT('Test connection') : rows.length ? dcsT('Refresh models') : dcsT('Get models');
    const plan = result?.catalog?.Plan;
    const limits = result?.catalog?.Limits || [];
    const timing = result?.problem ? dcsT(result.problem) : (rows.length ? [plan, dcsT('{count} models', {count: rows.length}), result.ms + ' ms'].filter(Boolean).join(' · ') : '');
    const waiting = useDetected && !result;
    return jsxs('div', {children: [
      !draft.id && row('Source', group(sources.map(name => jsx(O, {
        size: 'sm', variant: name === source ? 'primary' : 'ghost', 'aria-pressed': name === source,
        disabled: !!busy, onClick: () => name !== source && start(name === 'Custom API' ? protocols[0] : name),
        children: dcsT(name)
      }, name)))),
      row('Name', input('Name', draft.name, name => change({name}), dcsT('Optional display name'))),
      !limited && row('API type', select('API type', protocols, draft.protocol, protocol => change({protocol}))),
      !subscription && row('Base URL', input('Base URL', draft.base, base => change({base}),
        gateway ? 'http://127.0.0.1:3425/v1' : 'https://api.example.com/v1'),
        gateway ? button('Auto-detect', () => run('discover', {protocol: 'Magpie'}), 'ghost', waiting) : dcsT('Use HTTPS or a local address.')),
      !limited && row('Authentication', select('Authentication',
        [{value: 'auto', label: 'Protocol default'}, 'Bearer', 'x-api-key'], draft.auth || 'auto',
        auth => change({auth: auth === 'auto' ? '' : auth}))),
      !subscription && row(gateway ? 'Gateway key' : 'API key',
        input('API key', key, value => {setDraft(draft); setKey(value); setResult(null); setError('');},
          hasKey ? dcsT('In memory · leave blank to keep') : saved?.keyRequired && !clearKey ? dcsT('Re-enter key') : dcsT('Optional'), 'password'),
        jsxs('div', {children: ['Kept in memory until quit.',
          saved?.keyRequired && !clearKey && button('Clear key', () => {setClear(true); setKey(''); setResult(null);}, 'ghost')]})),
      row('Connection', button(waiting || busy === 'test' ? 'Checking…' : test,
        () => run('test', draft), 'secondary', waiting || (!subscription && !draft.base.trim()), 'ArrowClockwise'),
        timing || (subscription ? dcsT('Use the current sign-in in Codex.') : dcsT('Reads the catalog without sending a message.'))),
      limits.length > 0 && row('Remaining usage', limits.map(l =>
        jsx('div', {title: l.ResetsAt ? new Date(l.ResetsAt * 1000).toLocaleString() : '',
          children: (100 - l.UsedPercent) + '% · ' + dcsT('{count} min', {count: l.Minutes})}, l.Minutes))),
      rows.length > 0 && row('Available models', select('Available models', rows.map(r => r.ID),
        pick?.ID || '', model => change({model, effort: rows.find(r => r.ID === model)?.DefaultEffort || ''}))),
      !limited && row('Model ID', input('Model ID', draft.model, model => change({model}), dcsT('Enter a model ID')),
        dcsT('Choose from the catalog or enter an ID manually.')),
      limited && !rows.length && draft.model && row('Model ID', draft.model),
      subscription && pick?.Efforts?.length > 0 && row('Reasoning effort',
        select('Reasoning effort', pick.Efforts.map(value => ({value, label: dcsT(value)})), draft.effort, effort => change({effort}))),
      jsx('div', {className: 'flex justify-end gap-2 pt-3', children: [
        button('Cancel', () => edit(null), 'ghost'),
        button('Save model', () => run('save', draft), 'primary',
          !draft.model.trim() || (!subscription && !draft.base.trim()) || (limited && !pick))
      ]})
    ]});
  }

  function sourceRow(protocol) {
    const data = detected[protocol];
    const retry = jsx(O, {size: 'sm', variant: 'ghost', icon: 'ArrowClockwise', iconOnly: true,
      'aria-label': dcsT('Refresh {source}', {source: protocol}), disabled: !data || !!busy,
      onClick: () => detect(protocol, true)}, 'refresh');
    if (!data) return row(protocol, retry, dcsT('Checking…'));
    if (data.problem) return row(protocol, group([
      button('Configure', () => start(protocol)), retry
    ]), dcsT(data.problem));
    const models = data.catalog.Models;
    const base = data.base || '';
    const profiles = ordered.filter(p => p.protocol === protocol && p.base === base);
    const choice = choices[protocol];
    const selected = choice?.base === base && choice.preferred === preferred ? choice.model : profiles[0]?.model;
    const profile = dcsPick({protocol, base, model: selected}, models);
    const existing = profiles.find(p => p.model === profile.model);
    const current = existing && existing === ordered[0];
    const needsKey = existing?.keyRequired && !existing.hasKey;
    function useModel() {
      if (needsKey) edit(existing);
      else if (existing) void run('prefer', {id: existing.id});
      else void run('save', profile, true);
    }
    const description = [data.version && 'v' + data.version, dcsT('{count} models', {count: models.length}), data.ms + ' ms'].filter(Boolean).join(' · ');
    return row(protocol, group([
      select(dcsT('{source} model', {source: protocol}), models.map(m => m.ID), profile.model,
        model => setChoices(prev => ({...prev, [protocol]: {base, model, preferred}}))),
      button(needsKey ? 'Enter key' : current ? 'Preferred' : 'Set preferred', useModel, 'secondary', current && !needsKey),
      retry
    ]), description);
  }

  function library() {
    return jsxs('div', {children: [
      ...ordered.map((p, index) => jsx(W, {
        label: (p.name || p.model) + (index ? '' : ' · ' + dcsT('Preferred')),
        description: [p.name && p.model, p.protocol, dcsT(p.effort), p.base,
          p.keyRequired && !p.hasKey && dcsT('Re-enter key')].filter(Boolean).join(' · '),
        control: removing === p.id ? group([
          button('Cancel', () => setRemoving(''), 'ghost'),
          button('Confirm removal', () => run('delete', {id: p.id}))
        ]) : group([
          index > 0 && button('Set preferred', () => run('prefer', {id: p.id})),
          button('Edit', () => edit(p), 'ghost'),
          button('Remove', () => setRemoving(p.id), 'ghost')
        ])
      }, p.id)),
      row(items.length ? 'Add another model' : 'Add a model',
        button('Add model', () => start(protocols[0]), 'secondary', false, 'Add'),
        dcsT('Custom API, gateway keys and reasoning effort'))
    ]});
  }

  return jsxs(o.Fragment, {children: [
    !draft && jsx(me, {title: 'Model sources', children: builtins.map(sourceRow)}),
    jsx(me, {title: draft ? draft.id ? 'Edit model' : 'Add model' : 'Model library',
    children: jsxs('div', {children: [
      draft ? editor() : library(),
      error && jsx('p', {role: 'alert', className: 'mt-2 text-footnote text-danger', children: error}),
      notice && jsx('p', {role: 'status', className: 'mt-2 text-footnote text-secondary', children: notice})
    ]})})
  ]});
}
