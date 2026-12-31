// Stage only the runtime packages from a committed tree. Do not compile the
// Manager GUI or read the working copy's uncommitted source.
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync, renameSync, existsSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { createHash } from 'node:crypto';

const source = process.env.CS_MANAGER_DIR || join(homedir(), 'Documents/CS-Escape/CS-Manager');
const revision = '8fe005cf183accec6bacc12217d040512da6e68f';
const dest = '.build/manager';
const stamp = createHash('sha256').update(readFileSync(new URL(import.meta.url))).digest('hex');
if (existsSync(dest + '/.revision') && readFileSync(dest + '/.revision', 'utf8') === stamp) process.exit(0);
mkdirSync('.build', { recursive: true });
const stage = mkdtempSync('.build/source-');
const input = execFileSync('git', ['-C', source, 'archive', revision, '--',
  'go.mod', 'go.sum', 'resources/workspace', 'internal/desktop/custom_subscription.go',
  'internal/desktop/owned_file_unix.go', 'internal/macpublish',
  ...['chatgpt', 'localmodel', 'magpie', 'macworkspace', 'ownedfile', 'science',
    'versions', 'workspaceassets', 'wsl', 'hostcmd', 'linuxcs', 'linuxrelease', 'linuxworkspace/privatepath'].map(name => 'internal/' + name),
], { maxBuffer: 8 << 20 });
execFileSync('tar', ['-xf', '-', '-C', stage], { input });

function edit(file, from, to) {
  const path = join(stage, file);
  const text = readFileSync(path, 'utf8');
  if (text.split(from).length !== 2) throw Error('Unexpected Manager source in ' + file + ': ' + from);
  writeFileSync(path, text.replace(from, () => to));
}

edit('internal/desktop/custom_subscription.go', 'func completeSubscription(', 'func CompleteSubscription(');
edit('internal/macpublish/main_darwin.go', 'local.csescape.official-manager', 'local.declaude.science');
edit('internal/macworkspace/storage_darwin.go', 'workspaceDirName = "escape-workspace"', 'workspaceDirName = "workspace"');
edit('internal/macworkspace/identity_darwin.go', 'com.cretu.csmanager.science-runtime', 'local.declaude.science.runtime');
// Register the second authenticated route outside the size-limited Bun entry.
// Keep the original pre-handler on both POST endpoints.
edit('internal/workspaceassets/cli.go',
  'e.post("/api/preferences/choose-folder",{preHandler:mN},csRelease.pickFolder)', 'csRelease.routes(e,mN)');
edit('internal/workspaceassets/web.go', 'return relabel(web)',
  'if err := Customize(web); err != nil { return nil, err }\n\treturn relabel(web)');
edit('internal/workspaceassets/web.go', 'func webFiles(', 'var Customize func(map[string][]byte) error\n\nfunc webFiles(');
// The workspace may mix hosted services and callable tools. Only client
// tools have function schemas for the two OpenAI protocols. Keep explicitly
// required calls strict and leave the native Messages protocol untouched.
edit('internal/localmodel/workspace.go', 'responses := protocol == Responses', `responses := protocol == Responses
	callable := in.Tools[:0]
	chosen := false
	for _, tool := range in.Tools {
		if tool.Type != "" && tool.Type != "custom" {
			continue
		}
		if tool.Name == "" || len(tool.Schema) == 0 {
			return nil, errUnsupportedTool
		}
		chosen = chosen || tool.Name == in.Choice.Name
		callable = append(callable, tool)
	}
	if in.Choice.Type == "tool" && !chosen || in.Choice.Type == "any" && len(callable) == 0 {
		return nil, errUnsupportedTool
	}
	in.Tools = callable`);
writeFileSync(join(stage, '.revision'), stamp);
if (existsSync(dest)) renameSync(dest, stage + '-previous');
renameSync(stage, dest);
console.log('CS Manager ' + revision.slice(0, 7) + ' · private build tree ready');
