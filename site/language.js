// Set the language before the first paint, including on static subpaths.
(() => {
  const key = 'declaude-science.language';
  const meta = document.querySelector('meta[name=description]');
  const english = {title: document.title, description: meta.content};
  let preference = 'auto';
  try {
    const saved = localStorage.getItem(key);
    if (['zh', 'en'].includes(saved)) preference = saved;
  } catch { /* Storage may be disabled. */ }

  function apply() {
    const preferred = navigator.languages?.[0] || navigator.language;
    const system = /^zh(?:-|$)/i.test(preferred) ? 'zh' : 'en';
    const lang = preference === 'auto' ? system : preference;
    document.documentElement.lang = lang === 'zh' ? 'zh-Hans' : 'en';
    document.title = lang === 'zh' ? 'DeClaude Science — Mac 科研工作台' : english.title;
    meta.content = lang === 'zh'
      ? '免登录打开本地项目，选择你常用的模型，在中英文科研工作台里对照原始数据核对分析结果。'
      : english.description;
    const select = document.getElementById('language');
    if (select) {
      select.value = preference;
      select.options[0].textContent = lang === 'zh' ? '跟随系统' : 'Follow system';
      document.dispatchEvent(new Event('localechange'));
    }
  }

  apply();
  window.addEventListener('languagechange', apply);
  document.addEventListener('DOMContentLoaded', () => {
    document.getElementById('language').addEventListener('change', event => {
      preference = event.target.value;
      try {
        if (preference === 'auto') localStorage.removeItem(key);
        else localStorage.setItem(key, preference);
      } catch { /* Keep the selection for this page. */ }
      apply();
    });
    apply();
  });
})();
