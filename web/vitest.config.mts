import path from 'path';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	// the app compiles JSX with Next (tsconfig jsx=preserve); tests need a
	// real JSX transform to import components
	oxc: { jsx: { runtime: 'automatic' } },
	test: {
		environment: 'node',
		include: ['src/**/*.test.{ts,tsx}'],
	},
	resolve: {
		alias: {
			'@': path.resolve(import.meta.dirname, 'src'),
		},
	},
});
