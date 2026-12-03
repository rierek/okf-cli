// Shared recorder of the TUI docs media (build.mjs) and the approval captures (scripts/approval-shot/shot.mjs).
// composeTape() wraps a tape body in the vhs settings, recordTape() runs vhs and draws the key overlay with ffmpeg.
// The overlay is ffmpeg `overlay` fed by box images from ImageMagick: this ffmpeg has no drawtext, and vhs has no key overlay.
// Needs: vhs, ffmpeg, ffprobe, magick (all Homebrew).
import { execFileSync, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs';
import { basename, join } from 'node:path';
import { intervals, parseTape, stillLabels } from './timeline.mjs';

export const THEMES = {
	light: { vhs: 'Catppuccin Latte', tui: 'latte', bg: '#e6e9eef2', edge: '#7287fd', text: '#4c4f69' },
	dark: { vhs: 'Catppuccin Mocha', tui: 'mocha', bg: '#181825f2', edge: '#b4befe', text: '#cdd6f4' },
};
const FPS = 25; // frame rate of the vhs recording
const SIZE = { width: 1200, height: 700 };
const CANVAS = { w: 900, h: 56, margin: 14 }; // key overlay area, right-aligned at the bottom
const position = `x=W-w-${CANVAS.margin}:y=H-h-${CANVAS.margin}`;

export const sh = (cmd, args, opts = {}) => execFileSync(cmd, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'], ...opts });

export function needTools() {
	for (const tool of ['vhs', 'ffmpeg', 'ffprobe', 'magick']) {
		if (spawnSync('which', [tool]).status !== 0) throw new Error(`${tool} not found (brew install ${tool === 'ffprobe' ? 'ffmpeg' : tool})`);
	}
}

// `env` is the list of shell lines that set up the tape shell (they run hidden before the first visible key).
export function composeTape({ work, name, theme, env, body }) {
	// vhs takes a Screenshot asynchronously: the next key would already be in the picture, and a Screenshot on the last line is lost.
	const shots = (s) => s.replace(/^Screenshot\s+(\S+)\s*$/gm, (_, n) => `Screenshot "${work}/shots/${name}-${n}.${theme}.png"\nSleep 500ms`);
	return `Output "${work}/${name}.${theme}.mp4"
Set Shell bash
Set Width ${SIZE.width}
Set Height ${SIZE.height}
Set FontSize 14
Set FontFamily "JetBrains Mono"
Set Theme "${THEMES[theme].vhs}"
Set Padding 10
Set Framerate ${FPS}
Set TypingSpeed 0
Hide
Type \`${env.join('; ')}\` Enter
Sleep 300ms
Set TypingSpeed 110ms
Show
${shots(body)}
Sleep 500ms
`;
}

let fontFile;
function box(work, label, theme) {
	const t = THEMES[theme];
	const file = join(work, 'boxes', `${theme}-${Buffer.from(label).toString('hex')}.png`);
	if (existsSync(file)) return file;
	fontFile ??= process.env.OKF_MEDIA_FONT || sh('fc-match', ['-f', '%{file}', 'JetBrains Mono:bold']);
	const text = (label.trim() ? label : 'space').replace(/%/g, '%%').replace(/^@/, '\\@');
	sh('magick', ['-background', 'none', '-font', fontFile, '-pointsize', '19', '-fill', t.text, `label:${text}`, '-bordercolor', 'none', '-border', '14x9', file]);
	const [w, h] = sh('magick', ['identify', '-format', '%w %h', file]).split(' ').map(Number);
	sh('magick', ['-size', `${w}x${h}`, 'xc:none', '-fill', t.bg, '-stroke', t.edge, '-strokewidth', '2', '-draw', `roundrectangle 1,1,${w - 2},${h - 2},9,9`, file, '-composite', file]);
	return file;
}
const canvas = (work, labels, theme, out) => {
	if (labels.length === 0) return sh('magick', ['-size', `${CANVAS.w}x${CANVAS.h}`, 'xc:none', `PNG32:${out}`]);
	const parts = labels.flatMap((l, i) => (i ? ['(', '-size', '10x1', 'xc:none', ')', box(work, l, theme)] : [box(work, l, theme)]));
	sh('magick', [...parts, '-background', 'none', '-gravity', 'center', '+append', '-gravity', 'east', '-extent', `${CANVAS.w}x${CANVAS.h}`, `PNG32:${out}`]);
};

// Records `tape` (composed) and writes the GIF to `gifOut` (when given) and every Screenshot with overlay to stillOut(basename)
// (a path, or null to skip). `reuse` keeps the recording of an earlier run in `work`. `prepare` runs before every attempt: each one starts from the same state.
// vhs sometimes saves a blank screenshot (a few KB of flat colour) or none: record again then.
export function recordTape({ work, name, theme, tape, prepare = () => {}, gifOut, stillOut = () => null, reuse = false }) {
	for (const d of ['shots', 'boxes', 'seq']) mkdirSync(join(work, d), { recursive: true });
	const tapeFile = join(work, `${name}.${theme}.tape`);
	writeFileSync(tapeFile, tape);
	const parsed = parseTape(tape);
	for (let attempt = 1; !reuse; attempt++) {
		prepare();
		sh('vhs', [tapeFile], { stdio: ['ignore', 'ignore', 'inherit'] });
		const blank = parsed.stills.filter((s) => !existsSync(s.name) || statSync(s.name).size < 20000);
		if (!blank.length) break;
		if (attempt === 3) throw new Error(`blank screenshot after 3 attempts: ${blank.map((s) => s.name).join(', ')}`);
		console.warn(`${name}.${theme}: blank screenshot, recording again`);
	}
	if (gifOut) {
		const mp4 = join(work, `${name}.${theme}.mp4`);
		const real = parseFloat(sh('ffprobe', ['-v', 'error', '-show_entries', 'format=duration', '-of', 'csv=p=0', mp4]));
		const scale = real / parsed.duration;
		console.log(`${name}.${theme}: tape ${parsed.duration.toFixed(1)}s, video ${real.toFixed(1)}s, scale ${scale.toFixed(3)}`);

		// One overlay image per video frame (symlinks to the box image of the interval): the concat demuxer of ffmpeg drops
		// short images, a numbered sequence at the frame rate of the recording does not.
		// The sequence dir is private to this run: a leftover of an earlier run or a parallel run of the same tape cannot clash with it.
		const seq = mkdtempSync(join(work, 'seq', `${name}.${theme}-`));
		try {
			const ivs = intervals(parsed, scale).map((iv, i) => {
				const png = join(work, 'boxes', `${name}.${theme}.${i}.png`);
				canvas(work, iv.labels, theme, png);
				return { ...iv, png };
			});
			const frames = Math.ceil(real * FPS);
			for (let f = 0; f < frames; f++) {
				const at = (f + 0.5) / FPS;
				symlinkSync((ivs.find((iv) => at >= iv.from && at < iv.to) ?? ivs.at(-1)).png, join(seq, `${String(f).padStart(5, '0')}.png`));
			}
			sh('ffmpeg', ['-y', '-v', 'error', '-i', mp4, '-framerate', String(FPS), '-i', join(seq, '%05d.png'), '-filter_complex',
				`[1:v]format=rgba[k];[0:v][k]overlay=${position}:eof_action=pass,fps=10,scale=1000:-1:flags=lanczos,split[a][b];` +
				'[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=none:diff_mode=rectangle', gifOut]);
		} finally {
			rmSync(seq, { recursive: true, force: true });
		}
	}

	for (const still of parsed.stills) {
		const shot = basename(still.name);
		const out = stillOut(shot);
		if (!out) continue;
		const png = join(work, 'boxes', shot);
		canvas(work, stillLabels(parsed, still.t), theme, png);
		sh('ffmpeg', ['-y', '-v', 'error', '-i', still.name, '-i', png, '-filter_complex', `[0:v][1:v]overlay=${position},split[a][b];[a]palettegen[p];[b][p]paletteuse=dither=none`, out]);
	}
}
