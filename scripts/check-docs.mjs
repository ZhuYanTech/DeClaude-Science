// The version in npm/package.json selects the release being checked. Earlier
// versions and future plans do not have to follow the current release format.
import {readFileSync, statSync} from 'node:fs';
import {dirname, relative, resolve, sep} from 'node:path';
import {pathToFileURL} from 'node:url';

const repo = 'https://github.com/ZhuYanTech/DeClaude-Science';
const read = file => readFileSync(file, 'utf8').replaceAll('\r\n', '\n');
const prose = text => text.replace(/^```[^\n]*\n[\s\S]*?^```[ \t]*$/gm, '');
const links = /(!?)\[[^\]\n]*\]\((<[^>\n]+>|[^)\s]*)(?:\s+"[^"\n]*")?\)/g;
const stale = /[未待](?:在|向)?(?:GitHub|npm|公网|正式|对外|公开|线上|云端|本版|版本|\s)*(?:发布|上线)|发布(?:状态|流程|结果)?[仍尚]?待(?:验证|确认)|仅在?本机(?:交付|构建)|\b(?:TODO|TBD|FIXME|unreleased|not yet published)\b|待补充|待填写|未定稿/i;

function requireDoc(ok, message) {
  if (!ok) throw new Error(message);
}

function section(text, heading, level, file) {
  const prefix = '#'.repeat(level) + ' ';
  const blocks = text.split(new RegExp('^' + prefix, 'm')).slice(1);
  const found = blocks.filter(b => b.split('\n', 1)[0].split(/ · |：/)[0].trim() === heading);
  requireDoc(found.length === 1, `${file} 需要且只能有一个「${heading}」`);
  const body = found[0].split('\n').slice(1).join('\n').trim();
  requireDoc(body, `${file} 的「${heading}」为空`);
  return body;
}

// Repository docs use inline Markdown links and ATX headings. Check local
// targets and anchors offline, including screenshots linked as ordinary files.
function checkLinks(root, file, text) {
  for (const [, image, raw] of text.matchAll(links)) {
    const href = raw.replace(/^<|>$/g, '');
    const error = `${file} 无效链接 ${href}`;
    if (/^https?:\/\//i.test(href)) {
      requireDoc(new URL(href).hostname, error);
      continue;
    }
    const [path, fragment] = href.split('#');
    const target = path ? resolve(root, dirname(file), decodeURIComponent(path)) : resolve(root, file);
    requireDoc(href && !relative(root, target).startsWith('..' + sep) &&
      statSync(target, {throwIfNoEntry: false})?.isFile(), error);
    if (image || /\.(png|jpe?g|gif|webp|svg)$/i.test(path)) {
      requireDoc(statSync(target).size > 0, error);
      if (/\.png$/i.test(path)) {
        const data = readFileSync(target);
        requireDoc(data.length > 24 && data.toString('hex', 0, 8) === '89504e470d0a1a0a' &&
          data.readUInt32BE(16) && data.readUInt32BE(20), error + '（PNG 截图损坏）');
      }
    }
    if (fragment && target.endsWith('.md')) {
      const anchors = [...prose(read(target)).matchAll(/^#{1,6}\s+(.+)$/gm)].map(([, title]) =>
        title.trim().toLowerCase().replace(/[^\p{L}\p{N}_ -]/gu, '').replaceAll(' ', '-'));
      requireDoc(anchors.includes(decodeURIComponent(fragment)), error + '（标题不存在）');
    }
  }
}

// GitHub Release and npm render Markdown outside the source directory.
export function publicLinks(text, file, tag) {
  return text.replace(links, (full, image, raw) => {
    const path = raw.replace(/^<|>$/g, '');
    if (/^https?:/i.test(path)) return full;
    const base = image ? 'raw' : 'blob';
    const href = new URL(path, `${repo}/${base}/${tag}/${file}`);
    return full.replace('](' + raw, '](' + href);
  });
}

export function checkDocs(root, releaseTag) {
  const get = file => read(resolve(root, file));
  const {version, name} = JSON.parse(get('npm/package.json'));
  const tag = 'v' + version;
  const file = `docs/versions/${tag}.md`;
  const indexFile = 'docs/versions.md';
  requireDoc(/^\d+\.\d+\.\d+$/.test(version), 'npm/package.json 需要稳定版本号');
  requireDoc(get('internal/shell/customize.go').match(/^const Version\s*=\s*"([^"]+)"/m)?.[1] === version,
    `Go Version 与 npm ${version} 不一致`);
  if (releaseTag !== undefined) requireDoc(releaseTag === tag, `标签 ${releaseTag} 与 ${tag} 不一致`);

  const readme = prose(get('README.md'));
  const index = prose(get(indexFile));
  const detail = get(file);
  const current = section(index, tag, 2, indexFile).replace(/\n---$/, '').trim();
  requireDoc(readme.includes(`[本版说明 ${tag}](${file})`), `README.md 需链接本版说明 ${tag}`);
  requireDoc(detail.startsWith(`# ${tag} · `), `${file} 标题版本不一致`);
  const goals = section(current, '本版目标', 3, indexFile);
  const summary = section(current, '交付结果', 3, indexFile);
  requireDoc(current.includes(`](versions/${tag}.md)`) && /^- \S/.test(summary) && !summary.includes('\n') &&
    current.match(/^### /gm)?.length === 2,
    `${indexFile} 的 ${tag} 需要一条交付结果并链接本版详情`);

  const clean = prose(detail);
  const notes = section(clean, '更新说明', 2, file);
  const evidence = section(clean, '验收证据', 2, file);
  section(clean, '已知限制', 2, file);
  const count = goals.match(/^(?:[-*+] |\d+\. )\S/gm)?.length ?? 0;
  const results = notes.split('\n').filter(line => line.trim());
  requireDoc(count > 0 && results.length === count && results.every((line, i) =>
    line.startsWith(`${i + 1}. `) && line.slice(line.indexOf(' ') + 1).trim()),
    `${file} 更新说明需逐项对应 ${count} 个顶层目标，从 1 连续编号`);
  requireDoc(/\]\([^)]+\)/.test(evidence), `${file} 缺少验收证据链接`);
  for (const [source, text] of [['README.md', readme], [indexFile, summary], [file, clean]]) {
    const match = text.match(stale);
    requireDoc(!match, `${source} 有未定稿或过时的发布描述「${match?.[0]}」`);
  }
  requireDoc(!/待验证|待完成|进行中|未完成|待实现|待定/.test(summary + '\n' + notes), '交付结果或更新说明仍有待办');
  // A draft for the next version may already be in the index.
  checkLinks(root, indexFile, index.split(/^## /m, 1)[0] + current);
  checkLinks(root, 'AGENTS.md', prose(get('AGENTS.md')));
  checkLinks(root, 'README.md', readme);
  checkLinks(root, file, clean);
  // Follow the guides linked from the landing page without imposing
  // current conventions on the historical version archive.
  for (const [, , path] of readme.matchAll(links)) {
    const guide = path.split('#')[0];
    if (/^(?:docs\/[^/]+|CONTRIBUTING|SECURITY|CODE_OF_CONDUCT)\.md$/.test(guide) &&
        !['docs/versions.md', 'docs/background.md'].includes(guide)) {
      checkLinks(root, guide, prose(get(guide)));
    }
  }

  const prefix = `${repo}/blob/${tag}/`;
  const body = publicLinks(notes, file, tag);
  return {tag, count, notes: `## 更新说明\n\n${body}\n\n[安装和更新](${prefix}README.md#安装和更新) · [验收证据与已知限制](${prefix}${file}) · [npm ${version}](https://www.npmjs.com/package/${name}/v/${version})`};
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const result = checkDocs(process.cwd(), process.env.RELEASE_TAG);
    console.log(process.argv.includes('--notes') ? result.notes : `文档检查通过 ${result.tag}，${result.count} 项目标均有交付结果`);
  } catch (err) {
    console.error(err.message);
    process.exitCode = 1;
  }
}
