#!/usr/bin/env node
// Ratchets the Next.js First Load JS per route. Run `perf` to check, and
// `perf:update` only when a budget change is deliberate.
import { execSync } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const budgetPath = join(root, 'perf-budget.json');
const write = process.argv.includes('--write');

const output = execSync('pnpm exec next build', { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] });

const sizes = new Map();
for (const line of output.split('\n')) {
	// e.g. "├ ƒ /app/[workspaceId]/tasks   5.82 kB   333 kB"; small routes use B
	const route = line.match(/[┌├└]\s+[ƒ○]\s+(\S+)\s+(?:[\d.]+\s*kB|[\d.]+\s*B)\s+([\d.]+)\s*kB/);
	if (route) sizes.set(route[1], Number(route[2]));
	const shared = line.match(/First Load JS shared by all\s+([\d.]+)\s*kB/);
	if (shared) sizes.set('__shared', Number(shared[1]));
}
if (!sizes.size) {
	console.error('could not parse the Next build output');
	process.exit(1);
}

if (write || !existsSync(budgetPath)) {
	// current size plus the 10 kB headroom a route may grow before failing
	const budget = Object.fromEntries([...sizes].sort().map(([route, size]) => [route, Math.ceil((size + 10) * 10) / 10]));
	writeFileSync(budgetPath, `${JSON.stringify(budget, null, '\t')}\n`);
	console.log(`wrote ${budgetPath} from the current build`);
	process.exit(0);
}

const budget = JSON.parse(readFileSync(budgetPath, 'utf8'));
let failed = false;
for (const [route, size] of sizes) {
	const max = budget[route];
	if (max === undefined) {
		console.error(`${route}: ${size} kB has no budget; add it deliberately with perf:update`);
		failed = true;
	} else if (size > max) {
		console.error(`${route}: ${size} kB exceeds its ${max} kB budget`);
		failed = true;
	}
}
for (const route of Object.keys(budget)) {
	if (!sizes.has(route)) console.warn(`${route}: budget entry matches no route; remove it with perf:update`);
}
if (failed) process.exit(1);
console.log(`all ${sizes.size} entries are within budget`);
