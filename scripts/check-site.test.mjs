import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';

const read = path => readFileSync(new URL('../' + path, import.meta.url));
const html = read('site/index.html').toString();

test('主页下载与安装指南对应同一版，页内链接和本地资源有效', () => {
  const {version} = JSON.parse(read('npm/package.json'));
  const url = 'https://github.com/ZhuYanTech/DeClaude-Science/releases/download/' +
    `v${version}/DeClaude-Science-${version}-darwin-arm64.dmg`;
  assert.ok(html.includes(`href="${url}"`));
  assert.ok(read('README.md').includes(url));
  for (const [, path] of html.matchAll(/(?:href|src)="([^"]+)"/g)) {
    if (path.startsWith('#')) assert.ok(html.includes(`id="${path.slice(1)}"`), path);
    else if (!path.startsWith('https://')) assert.ok(read('site/' + path).length, path);
  }
  for (const [, path] of read('site/style.css').toString().matchAll(/url\('([^']+)'\)/g)) {
    assert.ok(read('site/' + path).length, path);
  }
});

test('双语展示使用对应版本的未修改截图', () => {
  const previous = {'models-en': 'v0.1.2/models', 'skills-en': 'v0.1.3/skill-en'};
  const views = Array.from(html.matchAll(/data-view="(\w+)"/g), m => m[1]);
  assert.deepEqual(views, ['session', 'models', 'skills']);
  for (const view of views) {
    for (const lang of ['zh', 'en']) {
      const file = view + '-' + lang;
      const source = previous[file] || 'v0.1.5/' + file;
      assert.ok(read(`site/images/${file}.png`).equals(read(`docs/versions/${source}.png`)), file);
    }
  }
});

test('跟随首选语言，记住手动选择，切回自动后响应系统语言变更', () => {
  const script = read('site/language.js').toString();
  const storage = new Map();
  function load(language) {
    const events = {};
    const on = (name, action) => { events[name] = action; };
    const select = {addEventListener: on, options: [{}]};
    const navigator = {languages: [language, 'zh-CN']};
    const document = {
      documentElement: {}, addEventListener: on, querySelector: () => ({}),
      getElementById: () => select, dispatchEvent() {}
    };
    const localStorage = {
      getItem: key => storage.get(key), setItem: (key, val) => storage.set(key, val),
      removeItem: key => storage.delete(key)
    };
    runInNewContext(script, {document, navigator, localStorage, Event, window: {addEventListener: on}});
    events.DOMContentLoaded();
    return {
      lang: () => document.documentElement.lang,
      choose: value => events.change({target: {value}}),
      changeSystem(value) { navigator.languages[0] = value; events.languagechange(); }
    };
  }
  assert.equal(load('zh-SG').lang(), 'zh-Hans');
  assert.equal(load('fr-FR').lang(), 'en');
  load('zh-CN').choose('en');
  const page = load('zh-CN');
  assert.equal(page.lang(), 'en');
  page.choose('auto');
  assert.equal(page.lang(), 'zh-Hans');
  page.changeSystem('en-US');
  assert.equal(page.lang(), 'en');
  assert.equal(storage.size, 0);
});
