#!/usr/bin/env node
// Ratchets the total client JS (gzip) of the static build; run `perf`, and `perf:update` only for a deliberate budget change.
import { execSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const budgetPath = join(root, 'perf-budget.json');
const write = process.argv.includes('--write');

execSync('pnpm exec vite build', { cwd: root, stdio: ['ignore', 'pipe', 'inherit'] });

const assetsDir = join(root, 'dist/client/assets');
const scripts = readdirSync(assetsDir).filter((file) => file.endsWith('.js'));
if (!scripts.length) {
	console.error('no client JS found in dist/client/assets');
	process.exit(1);
}

let totalBytes = 0;
for (const file of scripts) totalBytes += gzipSync(readFileSync(join(assetsDir, file))).length;
const totalKb = Math.ceil((totalBytes / 1024) * 10) / 10;

const budget = existsSync(budgetPath) ? JSON.parse(readFileSync(budgetPath, 'utf8')) : null;

if (write || !budget) {
	// current size plus the 10 kB headroom a change may grow before failing
	writeFileSync(budgetPath, `${JSON.stringify({ totalGzipKb: Math.ceil((totalKb + 10) * 10) / 10 }, null, '\t')}\n`);
	console.log(`wrote ${budgetPath} from the current build (${totalKb} kB)`);
	process.exit(0);
}

if (totalKb > budget.totalGzipKb) {
	console.error(`client JS is ${totalKb} kB gzip, over the ${budget.totalGzipKb} kB budget`);
	process.exit(1);
}
console.log(`client JS is ${totalKb} kB gzip, within the ${budget.totalGzipKb} kB budget`);
