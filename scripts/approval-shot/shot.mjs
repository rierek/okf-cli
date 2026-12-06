// Project recipe behind `just -g approval capture`: records terminal flows of `okf` and `okf tui` as PNG or looping GIF.
// Usage (via justfile): just approval-shot tape <tape>[#<shot>][?theme=dark] after <out.png|out.gif>
//
// <tape> is a repo-relative vhs tape (scripts/approval-shot/tapes/*.tape): plain vhs lines (Type, Enter, Sleep, Screenshot <name>),
// no Output/Set/Hide/Show. Header comments steer the run:
//   # catalogue: okft | <dir>       catalogue copied for the run; okft (default) = ~/.cache/okft-catalogue, the throwaway one
//   # seed: glossary                 run scripts/approval-shot/seed-glossary.sh on the copy (register demo, published tem and softarch)
//   # cwd: <dir under the work dir>  start directory of the shell (default kc = the copy)
//   # env: KEY=VALUE                 extra variable in the tape shell ($KC and $WORK expand, a leading ~/ is the home dir); repeatable
// The tape shell is bash with HOME=<work dir>, OKF=<go/bin/okf of this checkout>, KC=<copy> and the function
// okft() { "$OKF" --root "$KC" "$@"; } (the effect of the zsh function okft on the throwaway catalogue, without the build).
// out .png = the Screenshot named <shot> (default: the last one); out .gif = the whole recording. Both with the key overlay.
// Pace: key groups closer than 1.5 s fail the run (an Enter right after a Type is exempt).
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, readdirSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { composeTape, needTools, recordTape, THEMES } from '../tui-media/record.mjs';
import { parseTape, slowKeys } from '../tui-media/timeline.mjs';

const repo = fileURLToPath(new URL('../../', import.meta.url));
const okf = join(repo, 'go/bin/okf');
const [kind, target, side, out] = process.argv.slice(2);
const die = (msg) => { console.error(`approval-shot: ${msg}`); process.exit(1); };
if (kind !== 'tape') die(`kind "${kind}" is unknown: the recipe knows "tape"`);
if (side !== 'after') die('kind tape records the checkout of head only (side after)');
if (!/\.(png|gif)$/.test(out)) die(`out ${out} must end .png or .gif`);
needTools();
if (!existsSync(okf)) die('go/bin/okf is missing: run just go-build');

// target = <tape>[#<shot>][?theme=dark]
const [path, query = ''] = target.split('?');
const theme = new URLSearchParams(query).get('theme') ?? 'light';
if (!THEMES[theme]) die(`theme ${theme} is unknown: light or dark`);
const [tapePath, wantShot] = path.split('#');
const body = readFileSync(resolve(repo, tapePath), 'utf8');
// header values: a leading ~/ (also after KEY=) means the home dir, so committed tapes carry no host path
const tilde = (v) => v.replace(/^(\w+=)?~\//, `$1${homedir()}/`);
const head = (key) => [...body.matchAll(new RegExp(`^# ${key}: (.+)$`, 'gm'))].map((m) => tilde(m[1].trim()));

const parsed = parseTape(body);
const lastShot = parsed.stills.at(-1)?.name;
const shot = wantShot ?? lastShot;
if (out.endsWith('.png') && !shot) die(`${tapePath} has no Screenshot line for a .png`);
if (out.endsWith('.png') && !parsed.stills.some((s) => s.name === shot)) die(`${tapePath} has no "Screenshot ${shot}"`);
const slow = slowKeys(parsed);
if (slow.length) die(`${tapePath}: key groups closer than 1.5 s: ${slow.map((s) => `${s.label} after ${s.gap.toFixed(1)} s`).join(', ')}; add Sleep 1500ms (2s for a big effect)`);

// ---- work dir and scratch catalogue ----------------------------------------------------------------------------------
const name = basename(tapePath, '.tape');
const work = join(realpathSync('/tmp'), `okf-shot-${name}-${theme}`); // the TUI shows the resolved path
const live = realpathSync(join(homedir(), 'Obsidian/Knowledge-Catalogue'));
const source = head('catalogue')[0] ?? 'okft';
const origin = realpathSync(source === 'okft' ? join(homedir(), '.cache/okft-catalogue') : source);
if (`${origin}/`.startsWith(`${live}/`)) die(`${origin} is the live catalogue: capture runs on a throwaway copy only`);
const kc = join(work, 'kc');
const seed = head('seed')[0];
if (seed && seed !== 'glossary') die(`seed ${seed} is unknown: glossary`);

const prepare = () => {
	for (const f of ['kc', 'state', 'tasks.md', 'sent.md']) rmSync(join(work, f), { recursive: true, force: true });
	// APFS clone: a 300 MB catalogue copies in about a second; cp -R elsewhere.
	execFileSync('cp', [process.platform === 'darwin' ? '-cR' : '-R', origin, kc]);
	if (seed) execFileSync(join(repo, 'scripts/approval-shot/seed-glossary.sh'), [kc], { stdio: 'inherit' });
	mkdirSync(join(work, 'cfg/okf'), { recursive: true });
	writeFileSync(join(work, 'cfg/okf/config.toml'), `[tui]\ntheme = "${THEMES[theme].tui}"\n\n[tui.tracker]\nkind = "file"\nfile = "${work}/tasks.md"\n`);
};

const cwd = head('cwd')[0] ?? 'kc';
const extra = head('env').map((e) => `export ${e.replaceAll('$KC', kc).replaceAll('$WORK', work)}`);
const env = [
	// CI makes termenv treat stdout as no terminal (no colour): unset it, and ask for truecolor.
	'unset CI NO_COLOR VISUAL EDITOR HERDR_PANE_ID', 'export TERM=xterm-256color COLORTERM=truecolor PS1="$ "',
	`export HOME=${work} XDG_CONFIG_HOME=${work}/cfg XDG_STATE_HOME=${work}/state`, `export OKF=${okf} KC=${kc} OKFT_DIR=${repo.replace(/\/$/, '')} OKFT_ROOT=${kc}`,
	'okft() { "$OKF" --root "$KC" "$@"; }', ...extra, `cd ${work}/${cwd}`, 'clear',
];
// One recording serves every capture source of a tape: the recording stays in the work dir under a key of everything that
// shapes it (tape, binary, seed files, theme); the same key reuses it, so a tape with five screenshots records once per theme.
const walk = (d) => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(d, e.name)) : [join(d, e.name)]));
const hash = createHash('sha1').update(body).update(theme).update(readFileSync(okf)).update(`${origin}${source}`);
if (seed) for (const f of walk(join(repo, 'scripts/approval-shot')).filter((f) => !f.endsWith('.tape') && !f.endsWith('.mjs')).sort()) hash.update(readFileSync(f));
const keyFile = join(work, '.key');
const key = hash.digest('hex');
const reuse = existsSync(keyFile) && readFileSync(keyFile, 'utf8') === key && existsSync(join(work, `${name}.${theme}.mp4`));
const outAbs = resolve(out);
mkdirSync(dirname(outAbs), { recursive: true });
const isGif = outAbs.endsWith('.gif');
recordTape({
	work, name, theme, tape: composeTape({ work, name, theme, env, body }), prepare, reuse,
	gifOut: isGif ? outAbs : undefined,
	stillOut: (file) => (!isGif && file === `${name}-${shot}.${theme}.png` ? outAbs : null),
});
writeFileSync(keyFile, key);
console.log(`approval-shot: wrote ${out}${reuse ? ' (recording reused)' : ''}`);
