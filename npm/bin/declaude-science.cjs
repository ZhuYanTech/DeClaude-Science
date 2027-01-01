#!/usr/bin/env node
const {execFileSync} = require('node:child_process');
const {join} = require('node:path');
const {homedir} = require('node:os');

const args = process.argv.slice(2);
if (args.length > 1 || (args.length === 1 && !['--version', '--install', '--licenses', '--help'].includes(args[0]))) {
  console.error('Usage: declaude-science [--install | --version | --licenses | --help]');
  process.exit(2);
}
if (args[0] === '--help') {
  console.log('declaude-science installs and opens the app in ~/Applications. Use --install to install only or --version to check the packaged version. Use --licenses to print the licenses.');
  process.exit(0);
}
const app = 'DeClaude Science.app';
const bin = join(__dirname, '..', app, 'Contents/MacOS/DeClaude Science');
try {
  execFileSync(bin, [args[0] || '--install'], {stdio: 'inherit'});
  if (!args.length) execFileSync('/usr/bin/open', [join(homedir(), 'Applications', app)], {stdio: 'inherit'});
} catch (err) {
  if (!err.status) console.error(err.message);
  process.exit(err.status || 1);
}
