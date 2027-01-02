const buttons = document.querySelectorAll('[data-view]');
const preview = document.querySelector('.preview');
const photo = preview.querySelector('img');
const dialog = document.querySelector('dialog');
const full = dialog.querySelector('img');
const descriptions = {
  session: ['会话中的光变曲线与原始观测表', 'English photometry session with a summary table and stellar light curve'],
  models: ['模型来源、首选模型和自定义接口', 'Model sources, preferred model, and custom endpoints'],
  skills: ['科研技能列表与添加技能菜单', 'Research skills and the menu for adding a skill']
};

function display(view) {
  const zh = document.documentElement.lang === 'zh-Hans';
  for (const button of buttons) {
    const active = button.dataset.view === view;
    button.setAttribute('aria-pressed', String(active));
    document.getElementById(button.dataset.view).hidden = !active;
  }
  preview.dataset.shot = view;
  photo.alt = descriptions[view][zh ? 0 : 1];
  preview.setAttribute('aria-label', (zh ? '查看原图，' : 'View full screenshot, ') + photo.alt);
  const src = './images/' + view + (zh ? '-zh.png' : '-en.png');
  photo.src = preview.href = src;
  if (dialog.open) {
    full.src = src;
    full.alt = photo.alt;
  }
}

for (const button of buttons) {
  button.addEventListener('click', () => display(button.dataset.view));
}
document.addEventListener('localechange', () => {
  display(document.querySelector('[aria-pressed=true]').dataset.view);
});

preview.addEventListener('click', event => {
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || !dialog.showModal) return;
  event.preventDefault();
  full.src = photo.src;
  full.alt = photo.alt;
  dialog.showModal();
  full.parentElement.scrollTo(0, 0);
});
dialog.addEventListener('click', event => {
  if (event.target === dialog) dialog.close();
});
