import assert from 'node:assert/strict';
import {mkdirSync, mkdtempSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join} from 'node:path';
import test from 'node:test';
import {checkDocs, publicLinks} from './check-docs.mjs';

const detail = 'docs/versions/v1.2.3.md';
const index = 'docs/versions.md';
const files = {
  'AGENTS.md': '[进度](docs/versions.md)',
  'npm/package.json': '{"version":"1.2.3","name":"@zhuyan-tech/declaude-science"}',
  'internal/shell/customize.go': 'const Version = "1.2.3"',
  'README.md': '[本版说明 v1.2.3](docs/versions/v1.2.3.md)\n## 安装和更新',
  [index]: `## v1.2.4
### 本版目标
- [未来计划](versions/v1.2.4.md)

## v1.2.3
### 本版目标：改进启动
- 安装
  - 嵌套条目
- 启动
### 交付结果 · [本版详情](versions/v1.2.3.md)
- 安装与启动验证通过。

---

## v1.2.2
历史记录未发布公网版本。`,
  [detail]: `# v1.2.3 · 启动
[目标](../versions.md#v123)
## 更新说明
1. 支持拖放安装。
2. 显示[启动进度](../../README.md#安装和更新)。
## 验收证据
[代码](../../internal/shell/customize.go)
## 已知限制
手工拖放待验证，可用新账户操作。`,
};

function fixture(t, changes = {}) {
  const root = mkdtempSync(join(tmpdir(), 'dcs-docs-'));
  t.after(() => rmSync(root, {recursive: true, force: true}));
  for (const [path, text] of Object.entries({...files, ...changes})) {
    if (text === null) continue;
    mkdirSync(dirname(join(root, path)), {recursive: true});
    writeFileSync(join(root, path), text);
  }
  return root;
}

test('基于当前版本生成说明，保留其他版本和用户目标，链接固定到标签', t => {
  const {tag, count, notes} = checkDocs(fixture(t), 'v1.2.3');
  assert.equal(tag, 'v1.2.3');
  assert.equal(count, 2);
  assert.match(notes, /1\. 支持拖放安装/);
  assert.match(notes, /blob\/v1\.2\.3\/README\.md#/);
  assert.doesNotMatch(notes, /历史记录|未来计划|手工拖放/);
  assert.match(publicLinks(files['README.md'], 'README.md', tag), /blob\/v1\.2\.3\/docs\/versions\/v1\.2\.3\.md/);
});

test('拒绝不一致的计划标签', t => {
  assert.throws(() => checkDocs(fixture(t), 'v1.2.4'), /标签/);
});

for (const [name, changes, expected] of [
  ['版本索引没有当版目标', {[index]: files[index].replace('## v1.2.3','## v1.2.0')}, /需要且只能/],
  ['Go 与 npm 版本不一致', {'internal/shell/customize.go':'const Version = "1.2.4"'}, /Go Version/],
  ['README 指向旧版', {'README.md': files['README.md'].replaceAll('1.2.3','1.2.2')}, /README/],
  ['缺失详情', {[detail]: null}, /v1\.2\.3\.md/],
  ['详情标题过期', {[detail]: files[detail].replace('v1.2.3', 'v1.2.2')}, /标题版本/],
  ['缺少交付概要', {[index]: files[index].replace('交付结果','AI 执行记录')}, /交付结果/],
  ['多条过程记录', {[index]: files[index].replace('验证通过。','验证通过。\n- 新记录')}, /交付结果/],
  ['漏写一个目标', {[detail]: files[detail].replace(/^2\..+$/m, '')}, /逐项/],
  ['占位结果', {[detail]: files[detail].replace('支持拖放安装。','TODO')}, /未定稿/],
  ['缺少验收依据', {[detail]: files[detail].replace(/^\[代码\].+$/m,'已通过')}, /验收证据/],
  ['缺少已知限制', {[detail]: files[detail].replace('## 已知限制','## 临时记录')}, /已知限制/],
  ['目标仍未完成', {[detail]: files[detail].replace('支持拖放安装。','安装待验证')}, /待办/],
  ['残留本机状态', {[index]: files[index].replace('验证通过。','未发布公网版本。')}, /过时/],
  ['残留云端待办', {[detail]: files[detail]+'\n实际的云端发布待验证。'}, /过时/],
  ['错误标题锚点', {[detail]: files[detail].replace('#v123','#v1222')}, /标题不存在/],
  ['引用缺失截图', {[detail]: files[detail]+'\n![安装](missing.png)'}, /missing.png/],
  ['截图损坏', {[detail]: files[detail]+'\n[查看](bad.png)', 'docs/versions/bad.png':'text'}, /PNG/],
]) {
  test(name, t => assert.throws(() => checkDocs(fixture(t, changes)), expected));
}

test('检查首页延伸指南内的截图和链接', t => {
  const root = fixture(t, {
    'README.md': files['README.md'] + '\n[示例](docs/example.md#操作)',
    'docs/example.md': '## 操作\n![结果](missing.png)',
  });
  assert.throws(() => checkDocs(root), /example.md.*missing.png/);
});
