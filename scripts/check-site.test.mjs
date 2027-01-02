import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {test} from 'node:test';
import {runInNewContext} from 'node:vm';

const read = path => readFileSync(new URL('../' + path, import.meta.url));
const html = read('site/index.html').toString();

test('主页下载与安装指南对应同一版，页内链接和本地资源有效', () => {
  const {version, homepage} = JSON.parse(read('npm/package.json'));
  const url = 'https://github.com/ZhuYanTech/DeClaude-Science/releases/download/' +
    `v${version}/DeClaude-Science-${version}-darwin-arm64.dmg`;
  assert.ok(html.includes(`href="${url}"`));
  assert.ok(read('README.md').includes(url));
  assert.ok(read('README.md').includes(`](${homepage})`));
  assert.ok(html.includes(`/releases/tag/v${version}">v${version}</a>`));
  for (const [, tag] of html.matchAll(/\/releases\/tag\/v([\d.]+)/g)) assert.equal(tag, version);
  for (const [, path] of html.matchAll(/(?:href|src)="([^"]+)"/g)) {
    if (path.startsWith('#')) assert.ok(html.includes(`id="${path.slice(1)}"`), path);
    else if (!path.startsWith('https://')) assert.ok(read('site/' + path).length, path);
  }
  for (const [, path] of read('site/style.css').toString().matchAll(/url\('([^']+)'\)/g)) {
    assert.ok(read('site/' + path).length, path);
  }
});

test('只提供 macOS 下载，Windows 和 Linux CLI 均显示即将推出', () => {
  const links = [...html.matchAll(/href="[^"]*\/releases\/download\/[^"]+"/g)];
  assert.equal(links.length, 1);
  assert.match(links[0][0], /-darwin-arm64\.dmg"/);
  assert.match(html, /lang="zh">Windows 和 Linux 命令行版即将推出</);
  assert.match(html, /lang="en">Windows and Linux CLI coming soon</);
});

test('中英文展示分别使用 v0.1.5 的同语种实拍图，英文会话使用全英文样例', () => {
  const views = Array.from(html.matchAll(/data-view="(\w+)"/g), m => m[1]);
  assert.deepEqual(views, ['session', 'models', 'skills']);
  for (const view of views) {
    for (const lang of ['zh', 'en']) {
      const file = view + '-' + lang;
      const source = (lang === 'en' ? 'v0.1.6/site-' : 'v0.1.5/') + file;
      assert.ok(read(`site/images/${file}.png`).equals(read(`docs/versions/${source}.png`)), file);
    }
  }
});

test('首页标题、导航和安装指南一致，语言直接点选', () => {
  const nav = html.match(/<nav>([\s\S]*?)<\/nav>/)[1];
  assert.doesNotMatch(nav, /#workbench|工作台|Workbench/);
  const guide = html.match(/<section class="section" id="install">\s*<h2>(.*?)<\/h2>/)[1];
  assert.match(guide, /安装指南/);
  assert.match(guide, /Installation guide/);
  assert.ok(nav.includes(`href="#install">${guide}</a>`));
  assert.ok(html.includes('<h1 lang="zh">Claude Science 不能用不好用<span>我们绝不坐视不管</span></h1>'));
  assert.doesNotMatch(html, /<select\b/);
  assert.deepEqual([...html.matchAll(/type="radio" name="language" value="(\w+)"/g)].map(m => m[1]),
    ['auto', 'zh', 'en']);
});

test('两种语言各有八项卖点，并明示网络实测的范围', () => {
  const intro = html.match(/<section class="intro">([\s\S]*?)<\/section>/)[1];
  assert.ok(intro.includes('<p lang="zh">不反人性，为科研工作者做点实事</p>'));
  assert.ok(intro.includes('<p lang="en">Less friction. Real help for researchers.</p>'));
  const features = html.match(/<dl>([\s\S]*?)<\/dl>/)[1];
  const items = [...features.matchAll(/<dt>(.*?)<\/dt>/g)];
  assert.equal(items.length, 8);
  for (const lang of ['zh', 'en']) {
    for (const [, item] of items) assert.ok(item.includes(`lang="${lang}"`));
    assert.equal(features.split(`<dd lang="${lang}">`).length - 1, 8);
  }
  assert.match(features, /本地会话实测 0 次 Claude 网络请求/);
  assert.match(features, /Zero Claude requests in our local test/);
  assert.doesNotMatch(html, /stay in Chinese/);
});

test('跟随首选语言，记住手动选择，切回自动后响应系统语言变更', () => {
  const script = read('site/language.js').toString();
  const storage = new Map();
  function load(language) {
    const events = {};
    const on = (name, action) => { events[name] = action; };
    const group = {addEventListener: on, elements: ['auto', 'zh', 'en'].map(value => ({value}))};
    const navigator = {languages: [language, 'zh-CN']};
    const document = {
      documentElement: {}, addEventListener: on, querySelector: () => ({}),
      getElementById: () => group, dispatchEvent() {}
    };
    const localStorage = {
      getItem: key => storage.get(key), setItem: (key, val) => storage.set(key, val),
      removeItem: key => storage.delete(key)
    };
    runInNewContext(script, {document, navigator, localStorage, Event, window: {addEventListener: on}});
    events.DOMContentLoaded();
    return {
      lang: () => document.documentElement.lang,
      checked: () => group.elements.filter(option => option.checked).map(option => option.value),
      choose: value => events.change({target: {value}}),
      changeSystem(value) { navigator.languages[0] = value; events.languagechange(); }
    };
  }
  assert.equal(load('zh-SG').lang(), 'zh-Hans');
  assert.equal(load('fr-FR').lang(), 'en');
  load('zh-CN').choose('en');
  const page = load('zh-CN');
  assert.equal(page.lang(), 'en');
  assert.deepEqual(page.checked(), ['en']);
  page.choose('auto');
  assert.deepEqual(page.checked(), ['auto']);
  assert.equal(page.lang(), 'zh-Hans');
  page.changeSystem('en-US');
  assert.equal(page.lang(), 'en');
  assert.equal(storage.size, 0);
  page.choose('zh');
  page.changeSystem('fr-FR');
  assert.equal(page.lang(), 'zh-Hans');
  assert.deepEqual(page.checked(), ['zh']);
});
