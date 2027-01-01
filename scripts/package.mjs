import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {join, resolve} from 'node:path';
import {publicLinks} from './check-docs.mjs';

const dir = mkdtempSync(resolve('.build/pack-'));
const app = 'DeClaude Science.app';
const bin = 'Contents/MacOS/DeClaude Science';
const {name, version} = JSON.parse(readFileSync('npm/package.json'));
assert.equal(name, '@zhuyan-tech/declaude-science');
assert.match(version, /^\d+\.\d+\.\d+$/);
const title = 'DeClaude Science v' + version;
const root = resolve('dist');
const home = join(dir, 'home');
const env = {...process.env, HOME: home, npm_config_cache: join(dir, 'cache')};
const run = (command, args, cwd = dir) => execFileSync(command, args, {cwd, env, encoding: 'utf8'}).trim();
try {
  const src = join(dir, 'package');
  mkdirSync(home);
  cpSync('npm', src, {recursive: true});
  const readme = publicLinks(readFileSync('README.md', 'utf8'), 'README.md', 'v' + version);
  writeFileSync(join(src, 'README.md'), readme);
  cpSync(join(root, app), join(src, app), {recursive: true});
  assert.equal(run(join(src, app, bin), ['--version']), title);
  const [pack] = JSON.parse(run('npm', ['pack', '--ignore-scripts', '--json', '--pack-destination', root], src));
  assert.equal(pack.filename, 'zhuyan-tech-declaude-science-' + version + '.tgz');
  const file = join(root, pack.filename);
  run('npm', ['install', '--global', '--prefix', home, '--offline', '--ignore-scripts', '--no-audit', '--no-fund', file]);
  const cli = join(home, 'bin/declaude-science');
  assert.equal(run(cli, ['--version']), title);
  assert.equal(run(cli, ['--licenses']), ['LICENSE', 'THIRD_PARTY_NOTICES.txt']
    .map(path => readFileSync(path, 'utf8').trimEnd()).join('\n\n'));
  run(cli, ['--install']);
  run(cli, ['--install']);
  const installed = join(home, 'Applications', app);
  run('/usr/bin/codesign', ['--verify', '--deep', '--strict', installed]);
  assert.equal(run(join(installed, bin), ['--version']), title);
  const archive = join(root, 'DeClaude-Science-' + version + '-darwin-arm64.zip');
  run('/usr/bin/ditto', ['-c', '-k', '--norsrc', '--keepParent', installed, archive]);
  run('/usr/bin/unzip', ['-t', archive]);
  console.log(pack.filename, pack.integrity);
  console.log('Offline install, repeat install and signature OK:', title);
} finally {
  rmSync(dir, {recursive: true, force: true});
}
