// Records the GIFs and screenshots of the TUI docs page (wiki/features/tui.mdx).
// Usage: just docs-tui-media [name ...] [--theme=light|dark]
//
// For every tape in tapes/ and both themes (light = Catppuccin Latte, dark = Catppuccin Mocha) it
//   1. runs `vhs` on the tape against a throwaway copy of the golden fixture, in an isolated HOME / XDG setup,
//   2. draws each pressed key as a box at the bottom right (record.mjs),
//   3. writes site/public/media/tui/<name>.<theme>.gif and <name>-<shot>.<theme>.png.
// Needs: vhs, ffmpeg, ffprobe, magick (all Homebrew), go/bin/okf (just go-build). Never touches the user config, the live
// catalogue or the real clipboard: the tape shell gets a PATH that holds only a fake herdr and a few tools (no pbcopy).
import { chmodSync, cpSync, existsSync, mkdirSync, readdirSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { composeTape, needTools, recordTape, sh, THEMES } from './record.mjs';

const repo = fileURLToPath(new URL('../../', import.meta.url));
const okf = join(repo, 'go/bin/okf');
const fixture = join(repo, 'tests/catalogue');
const tapeDir = fileURLToPath(new URL('./tapes/', import.meta.url));
const outDir = join(repo, 'site/public/media/tui');
// A fixed, short work path: the TUI header shows the catalogue root, and it should read well in the GIFs.
const work = join(realpathSync('/tmp'), 'okf-tui-media'); // the TUI shows the resolved path: /private/tmp on macOS

const only = process.argv.slice(2).find((a) => a.startsWith('--theme='))?.slice(8);
const names = process.argv.slice(2).filter((a) => !a.startsWith('--'));
needTools();
if (!existsSync(okf)) throw new Error('go/bin/okf is missing: run just go-build');

// ---- throwaway environment -------------------------------------------------------------------------------------------
rmSync(work, { recursive: true, force: true });
for (const d of ['state', 'bin']) mkdirSync(join(work, d), { recursive: true });
for (const d of [join(work, 'kc'), join(work, 'kc-bare')]) cpSync(fixture, d, { recursive: true });
const isolated = { PATH: process.env.PATH, HOME: work };
sh(okf, ['--root', join(work, 'kc'), 'build-index'], { env: isolated });
// kc-bare keeps no index: the index tape builds it live (record() copies it again before every recording).
if (process.env.VOYAGE_API_KEY) sh(okf, ['--root', join(work, 'kc'), 'build-semantic-index'], { env: { ...isolated, VOYAGE_API_KEY: process.env.VOYAGE_API_KEY } });
else console.warn('VOYAGE_API_KEY is not set: semantic index skipped, the semantic dot stays grey and find runs lexical only');

// The shell of every tape sees only these tools: no pbcopy/wl-copy (real clipboard), no real herdr, no editor.
symlinkSync(okf, join(work, 'bin/okf'));
for (const tool of ['clear', 'cat']) symlinkSync(sh('which', [tool]).trim(), join(work, 'bin', tool));
writeFileSync(join(work, 'agents.json'), JSON.stringify({ id: 'x', result: { type: 'agent_list', agents: [
	{ agent: 'claude', agent_status: 'idle', pane_id: 'wA:p2', workspace_id: 'wA', cwd: join(work, 'kc'), terminal_title_stripped: 'write the release notes' },
	{ agent: 'omp', agent_status: 'working', pane_id: 'wA:p3', workspace_id: 'wA', cwd: join(work, 'kc'), terminal_title_stripped: 'review the runbooks' },
	{ agent: 'omp', agent_status: 'blocked', pane_id: 'wA:p4', workspace_id: 'wA', cwd: '/srv/other', terminal_title_stripped: 'waits for approval' },
] } }));
writeFileSync(join(work, 'bin/herdr'), `#!/bin/sh
# Fake herdr of the media run: the pane under the popup runs no agent, three agents are listed, send-text is recorded.
case "$1 $2" in
"pane get") echo '{"id":"x","result":{"pane":{"pane_id":"wA:p1","workspace_id":"wA"},"type":"pane_info"}}' ;;
"agent list") cat ${work}/agents.json ;;
"pane send-text") printf '%s\\n' "$4" > ${work}/sent.md; echo '{"id":"x","result":{}}' ;;
*) echo '{"id":"x","result":{}}' ;;
esac
`);
chmodSync(join(work, 'bin/herdr'), 0o755);
for (const [name, t] of Object.entries(THEMES)) {
	mkdirSync(join(work, `cfg-${name}/okf`), { recursive: true });
	writeFileSync(join(work, `cfg-${name}/okf/config.toml`), `[tui]\ntheme = "${t.tui}"\n\n[tui.tracker]\nkind = "file"\nfile = "${work}/tasks.md"\n`);
}

// ---- tapes -----------------------------------------------------------------------------------------------------------
// A tape body may start with `# cwd: <dir under the work dir>` (default kc: okf tui finds the catalogue above it).
function record(name, theme) {
	const body = readFileSync(join(tapeDir, `${name}.tape`), 'utf8');
	const cwd = /^# cwd: (\S+)/m.exec(body)?.[1] ?? 'kc';
	const env = [
		// CI makes termenv treat stdout as no terminal (no colour, or ANSI-16 when forced): unset it, and ask for truecolor.
		'unset CI NO_COLOR VISUAL EDITOR HERDR_PANE_ID', 'export TERM=xterm-256color COLORTERM=truecolor PS1="$ "',
		`export PATH=${work}/bin HOME=${work} XDG_CONFIG_HOME=${work}/cfg-${theme} XDG_STATE_HOME=${work}/state`,
		'export HERDR_ACTIVE_PANE_ID=wA:p1', `cd ${work}/${cwd}`, 'clear',
	];
	// vhs inherits this environment; the shell of the tape resets what matters. VOYAGE_API_KEY passes through.
	// Every attempt starts from the same state (tasks, sent text, an unindexed kc-bare).
	const prepare = () => {
		for (const f of ['tasks.md', 'sent.md']) rmSync(join(work, f), { force: true });
		rmSync(join(work, 'kc-bare'), { recursive: true, force: true });
		cpSync(fixture, join(work, 'kc-bare'), { recursive: true });
	};
	recordTape({ work, name, theme, tape: composeTape({ work, name, theme, env, body }), prepare, gifOut: join(outDir, `${name}.${theme}.gif`), stillOut: (shot) => join(outDir, shot) });
}

mkdirSync(outDir, { recursive: true });
const tapes = readdirSync(tapeDir).filter((f) => f.endsWith('.tape')).map((f) => f.replace(/\.tape$/, '')).filter((n) => !names.length || names.includes(n));
if (!tapes.length) throw new Error(`no tape matches ${names.join(', ')}`);
for (const name of tapes) for (const theme of Object.keys(THEMES).filter((t) => !only || t === only)) record(name, theme);
console.log(`\nmedia in ${outDir}:`);
console.log(readdirSync(outDir).sort().join('\n'));
