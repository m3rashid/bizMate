import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { DiffView } from './diffView';

vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

describe('DiffView', () => {
	// the rendered diff must stay left-to-right even in an RTL document
	it('renders proposed fields as readable rows, not JSON', () => {
		const html = renderToStaticMarkup(
			createElement(DiffView, {
				diff: {
					operation: 'create',
					object_type: 'form',
					after: { title: 'Student Registration', form_body: { elements: [{ label: 'Name', type: 'text' }] } },
				},
			})
		);
		expect(html).toContain('dir="ltr"');
		expect(html).toContain('Title');
		expect(html).toContain('Student Registration');
		expect(html).toContain('Form body');
		expect(html).toContain('Name');
		expect(html).not.toContain('{');
		expect(html).not.toContain('&quot;');
	});

	it('shows a plain message when there are no field details', () => {
		const html = renderToStaticMarkup(createElement(DiffView, { diff: { operation: 'delete', object_type: 'task' } }));
		expect(html).toContain('No field details for this change');
		expect(html).not.toContain('{');
	});
});
