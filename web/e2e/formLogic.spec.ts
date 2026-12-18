import { authFile, expect, test, uniqueSuffix } from './fixtures';
import { createForm, deleteForm, FormElement } from './formFactory';

test.use({ storageState: authFile('owner') });

function showRule(field: string, operator: string, value: unknown) {
	return { match: 'all', groups: [{ match: 'all', conditions: [{ field, operator, value }] }] };
}

test.describe('form logic designer', () => {
	test('@core builds a show rule with any/all groups and previews it', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Logic Designer ${suffix}`,
			body: [
				{ id: 'logic-role', name: 'radioInput', props: { name: 'role', label: 'Role', options: ['owner', 'admin', 'member'] } },
				{ id: 'logic-company', name: 'input', props: { name: 'company', label: 'Company' } },
			],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/designer`);

			await page.locator('div.group').filter({ hasText: 'Company' }).first().click();

			const logicPanel = page
				.locator('details')
				.filter({ has: page.getByText('Logic', { exact: true }) })
				.first();
			await logicPanel.getByRole('button', { name: 'Add show condition' }).click();

			await logicPanel.locator('#field-0-0').selectOption('role');
			await logicPanel.locator('select#value-0-0').selectOption('owner');

			await logicPanel.getByRole('button', { name: 'Add condition group' }).click();
			await logicPanel.locator('#field-1-0').selectOption('role');
			await logicPanel.locator('select#value-1-0').selectOption('admin');
			await logicPanel.locator('#match').selectOption('any');

			// the preview walks the form with sample answers
			const preview = page.locator('details').filter({ has: page.getByText('Logic preview', { exact: true }) });
			await preview.getByText('Logic preview', { exact: true }).click();
			await preview.locator('#sample-role').selectOption('member');
			await expect(preview.getByText(/Company · hidden/)).toBeVisible();

			await preview.locator('#sample-role').selectOption('admin');
			await expect(preview.getByText(/Company · shown/)).toBeVisible();

			// save, then reload the designer: the server accepted the new prop shape
			await page.getByRole('button', { name: 'Save & preview' }).click();
			await page.waitForURL(/\/preview/);
			// the preview route keeps navigating (to ?page=1) after the first URL change; webkit interrupts a goto that races it
			await expect(async () => {
				await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/designer`);
			}).toPass();
			await page.locator('div.group').filter({ hasText: 'Company' }).first().click();
			await expect(
				page
					.locator('details')
					.filter({ has: page.getByText('Logic', { exact: true }) })
					.first()
					.locator('#field-0-0')
			).toHaveValue('role');
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core logic health flags circular references', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const cyclic: FormElement[] = [
			{ id: 'cycle-a', name: 'input', props: { name: 'a', label: 'A', logic: { show: showRule('b', 'exists', null) } } },
			{ id: 'cycle-b', name: 'input', props: { name: 'b', label: 'B', logic: { show: showRule('a', 'exists', null) } } },
		];
		const formId = await createForm(owner, fixtures.workspace.id, { title: `E2E Logic Health ${suffix}`, body: cyclic });

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/designer`);
			const health = page.locator('details').filter({ has: page.getByText('Logic health', { exact: true }) });
			await health.getByText('Logic health', { exact: true }).click();
			await expect(health.getByText(/Circular condition/)).toBeVisible();
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core a page jump can end the form and the fill page submits early', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E End Jump ${suffix}`,
			body: [
				{ id: 'end-kind', name: 'input', props: { name: 'kind', label: 'Kind' } },
				{ id: 'end-break-1', name: 'pageBreak', props: { title: 'Step two' } },
				{ id: 'end-personal', name: 'input', props: { name: 'personalNote', label: 'Personal note' } },
				{ id: 'end-break-2', name: 'pageBreak', props: { title: 'Step three' } },
				{ id: 'end-company', name: 'input', props: { name: 'company', label: 'Company' } },
			],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/designer`);
			await page.locator('div.group').filter({ hasText: 'Step two' }).first().click();

			const logicPanel = page
				.locator('details')
				.filter({ has: page.getByText('Logic', { exact: true }) })
				.first();
			await logicPanel.getByRole('button', { name: 'Add jump rule' }).click();
			await logicPanel.locator('#field-0-0').selectOption('kind');
			// the value control adapts to the referenced field: a plain input stays a text box
			await logicPanel.locator('#value-0-0').fill('personal');
			await logicPanel.locator('#jump-target-0').selectOption('end');

			// explicit save (and its preview navigation) before leaving the designer
			const saveButton = page.getByRole('button', { name: 'Save & preview' });
			await expect(saveButton).toBeEnabled({ timeout: 10_000 });
			await saveButton.click();
			await page.waitForURL(/\/preview/);

			// fill the form: the end jump turns the next step into a submit
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await page.getByLabel('Kind').fill('personal');
			await expect(page.getByRole('button', { name: 'Send response' })).toBeVisible();
			await expect(page.getByRole('button', { name: 'Next' })).toHaveCount(0);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core conditional notifications route a response to the right member', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const member = await apiAs('member');
		const viewer = await apiAs('viewer');
		const title = `E2E Route ${suffix}`;
		const formId = await createForm(owner, fixtures.workspace.id, {
			title,
			body: [{ id: 'route-role', name: 'radioInput', props: { name: 'role', label: 'Role', options: ['owner', 'admin'] } }],
		});

		try {
			// one routing rule from the form settings: role equals owner notifies the member
			await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
			const card = page.locator('div.relative.h-min', { hasText: title }).first();
			await card.getByRole('button', { name: 'Edit Form' }).click();
			const dialog = page.getByRole('dialog');
			await dialog.getByRole('button', { name: 'Add rule' }).click();
			await dialog.locator('#field-0-0').selectOption('role');
			await dialog.locator('select#value-0-0').selectOption('owner');
			await dialog.locator('#notify-0').selectOption(fixtures.users.member.id);
			const saved = page.waitForResponse((response) => response.url().includes('/forms/update'));
			await dialog.getByRole('button', { name: 'Save' }).click();
			await saved;
			await expect(dialog).toBeHidden();

			// a matching response notifies the member; the notification is written asynchronously, so poll for it
			const submit = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, { data: { response: { role: 'owner' } } });
			expect(submit.status()).toBe(201);

			await expect
				.poll(
					async () => {
						const body = await (await member.get(`/api/${fixtures.workspace.id}/notifications/all`)).json();
						return body.data.docs.some((item: { title: string }) => item.title.includes(title));
					},
					{ timeout: 15_000 }
				)
				.toBe(true);
			const viewerNotifications = await (await viewer.get(`/api/${fixtures.workspace.id}/notifications/all`)).json();
			expect(viewerNotifications.data.docs.some((item: { title: string }) => item.title.includes(title))).toBe(false);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core the designer rejects a condition on a deleted field', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Dangling ${suffix}`,
			body: [
				{ id: 'dangling-a', name: 'input', props: { name: 'a', label: 'A' } },
				{ id: 'dangling-b', name: 'input', props: { name: 'b', label: 'B' } },
			],
		});

		try {
			// the server refuses a body whose condition references a deleted field
			const response = await owner.post(`/api/${fixtures.workspace.id}/forms/${formId}/update-form-body`, {
				data: {
					form_body: [{ id: 'dangling-b', name: 'input', props: { name: 'b', label: 'B', logic: { show: showRule('gone', 'equals', 'x') } } }],
				},
			});
			expect(response.status()).toBe(400);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});
