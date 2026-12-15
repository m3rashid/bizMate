import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { DiffView } from './diffView';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

describe('DiffView', () => {
	// the rendered diff must stay left-to-right even in an RTL document
	it('renders proposed fields in an LTR block', () => {
		const html = renderToStaticMarkup(
			createElement(DiffView, { diff: { operation: 'update', object_type: 'task', after: { title: 'Follow up', status: 'todo' } } })
		);
		expect(html).toContain('dir="ltr"');
		expect(html).toContain('Follow up');
		expect(html).toMatchInlineSnapshot(
			`"<div class="mt-2 text-xs"><p class="font-medium text-gray-700">Proposed change: update task</p><dl dir="ltr" class="mt-2 grid grid-cols-1 gap-1 font-mono"><div class="flex gap-2 rounded bg-emerald-50/60 px-1"><span aria-hidden="true" class="shrink-0 text-emerald-700">+</span><dt class="w-32 shrink-0 text-gray-500">title</dt><dd class="min-w-0 break-words text-gray-800">Follow up</dd></div><div class="flex gap-2 rounded bg-emerald-50/60 px-1"><span aria-hidden="true" class="shrink-0 text-emerald-700">+</span><dt class="w-32 shrink-0 text-gray-500">status</dt><dd class="min-w-0 break-words text-gray-800">todo</dd></div></dl></div>"`
		);
	});
});
