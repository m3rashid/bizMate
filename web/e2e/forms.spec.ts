import { authFile, expect, test, uniqueSuffix } from './fixtures';
import { createForm, deleteForm, sampleFormBody } from './formFactory';
import { mailBodyTo } from './mailbox';

test.use({ storageState: authFile('owner') });

test.describe('forms list', () => {
	// No search spec: the forms UI has no search control (the header search is
	// commented out) and the pagination API accepts only page/limit.
	test('@core lists the workspace forms with their actions', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);

		await expect(page.getByRole('heading', { name: 'Forms', exact: true })).toBeVisible();
		await expect(page.getByRole('button', { name: 'New form' })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Export' })).toBeVisible();
		await expect(page.locator('a[href*="/forms/"][href$="/preview"]').first()).toBeVisible();
	});

	test('opens the designer from the form title and returns to the list', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
		await page.locator('a[href*="/forms/"][href$="/designer"]').first().click();
		await page.waitForURL(/\/forms\/[0-9a-f-]+\/designer/);

		await page.getByRole('link', { name: 'Back to Forms' }).click();
		await page.waitForURL(new RegExp(`/app/${fixtures.workspace.id}/forms$`));
		await expect(page.getByRole('heading', { name: 'Forms', exact: true })).toBeVisible();
	});

	test('paginates to the next page and back', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const created: string[] = [];
		try {
			// page size is 15 and the seeded workspace has fewer forms: add enough
			// rows so a second page definitely exists regardless of parallel writers
			for (let index = 0; index < 12; index++) {
				created.push(await createForm(owner, fixtures.workspace.id, { title: `E2E Paginate ${index} ${suffix}` }));
			}

			await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
			const next = page.getByRole('button', { name: 'Next' });
			await expect(next).toBeEnabled();
			// retried: a click can be swallowed while the page is still settling
			await expect(async () => {
				await next.click();
				await expect(page).toHaveURL(/page=2/, { timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
			await expect(page.getByText(/Showing\s*16/)).toBeVisible();

			await expect(async () => {
				await page.getByRole('button', { name: 'Previous' }).click();
				await expect(page).toHaveURL(/page=1/, { timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
		} finally {
			for (const formId of created) await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core exports the forms table as a CSV download', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
		await page.getByRole('button', { name: 'Export' }).click();

		const dialog = page.getByRole('dialog');
		await expect(dialog.getByRole('heading', { name: 'Export Data' })).toBeVisible();
		await expect(dialog.getByText('Select Columns to include')).toBeVisible();

		// the format listbox starts with an empty submitted value, so pick CSV
		// explicitly; the click is retried because WebKit sometimes drops the
		// first one while the modal is still animating in
		const formatButton = dialog.locator('button[aria-haspopup="listbox"]').first();
		await expect(async () => {
			await formatButton.click();
			await page.getByRole('option', { name: 'CSV', exact: true }).click({ timeout: 2_000 });
		}).toPass({ timeout: 30_000 });

		const downloadPromise = page.waitForEvent('download');
		await dialog.getByRole('button', { name: 'Export', exact: true }).click();
		const download = await downloadPromise;
		expect(download.suggestedFilename()).toMatch(/\.csv$/);
	});
});

test.describe('form creation validation', () => {
	test('rejects a form without any element', async ({ apiAs, fixtures }) => {
		const owner = await apiAs('owner');
		const response = await owner.post(`/api/${fixtures.workspace.id}/forms/create`, {
			data: { title: 'Empty Form', submit_text: 'Submit', cancel_text: 'Cancel', form_body: [] },
		});
		expect(response.ok()).toBe(false);
	});

	test('rejects an element with no name and a select with no options', async ({ apiAs, fixtures }) => {
		const owner = await apiAs('owner');
		const base = { title: 'Invalid body', submit_text: 'Submit', cancel_text: 'Cancel' };

		const nameless = await owner.post(`/api/${fixtures.workspace.id}/forms/create`, {
			data: { ...base, form_body: [{ id: 'e2e-nameless', name: 'input', props: { label: 'No name' } }] },
		});
		expect(nameless.status()).toBe(400);

		const optionless = await owner.post(`/api/${fixtures.workspace.id}/forms/create`, {
			data: { ...base, form_body: [{ id: 'e2e-optionless', name: 'singleSelectInput', props: { name: 'choice', label: 'Choice', options: [] } }] },
		});
		expect(optionless.status()).toBe(400);
	});

	test('a new form starts with one element so it is never empty', async ({ page, fixtures, apiAs }, testInfo) => {
		const owner = await apiAs('owner');
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
		await page.getByRole('button', { name: 'New form' }).click();
		const dialog = page.getByRole('dialog');
		await dialog.getByLabel(/^Title/).fill(`E2E Non Empty ${uniqueSuffix(testInfo)}`);
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await page.waitForURL(/\/forms\/[0-9a-f-]+\/designer/);
		const formId = page.url().match(/forms\/([0-9a-f-]+)\/designer/)![1];

		try {
			const form = await (await owner.get(`/api/${fixtures.workspace.id}/forms/one/${formId}`)).json();
			expect((form.data.form_body as unknown[]).length).toBeGreaterThan(0);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('form designer and preview', () => {
	test('@core the designer adds and edits an element, then saves it to preview', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);

		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
		await page.getByRole('button', { name: 'New form' }).click();

		const dialog = page.getByRole('dialog');
		await dialog.getByLabel(/^Title/).fill(`E2E Designer ${suffix}`);
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await page.waitForURL(/\/forms\/[0-9a-f-]+\/designer/);
		const formId = page.url().match(/forms\/([0-9a-f-]+)\/designer/)![1];

		try {
			// form-level button texts are edited with nothing selected and must persist
			await page.locator('input[name="submitText"]').fill('Send it now');
			await page.locator('input[name="cancelText"]').fill('Go back');

			await page.getByText('Text Input', { exact: true }).click();
			await expect(page.getByRole('heading', { name: 'Element settings' })).toBeVisible();
			const sidebar = page.locator('form').filter({ has: page.getByRole('heading', { name: 'Element settings' }) });
			// ids repeat between the designer canvas and the sidebar, so target inputs directly
			await sidebar.locator('input[name="name"]').fill('e2eField');
			await sidebar.locator('input[name="label"]').fill('E2E Field Label');
			// settings apply live: the canvas has the label before saving
			await expect(page.locator('form').first().getByText('E2E Field Label')).toBeVisible();

			// retried: a re-render can swallow the click while the designer settles
			await expect(async () => {
				await page.getByRole('button', { name: 'Save & preview' }).click();
				await expect(page).toHaveURL(/\/preview/, { timeout: 5_000 });
			}).toPass({ timeout: 30_000 });
			await expect(page.getByLabel('E2E Field Label')).toBeVisible();
			await expect(page.getByRole('button', { name: 'Send it now' })).toBeVisible();
			await expect(page.getByRole('button', { name: 'Go back' })).toBeVisible();
		} finally {
			await deleteForm(await apiAs('owner'), fixtures.workspace.id, formId);
		}
	});

	test('previews a form with its fields and a disabled submit', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms/${fixtures.sampleFormId}/preview`);

		await expect(page.getByLabel('Full name')).toBeVisible();
		await expect(page.getByLabel('Email')).toBeVisible();
		await expect(page.getByRole('button', { name: 'Submit' })).toBeDisabled();
	});
});

test.describe('form responses and analytics', () => {
	test('@core a user fills a form and the response appears on the responses page', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, { title: `E2E Fill ${suffix}` });

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.getByLabel('Full name')).toBeVisible();

			// required fields are enforced before anything is submitted (native validation)
			await page.getByRole('button', { name: 'Send response' }).click();
			expect(await page.getByLabel('Full name').evaluate((el: HTMLInputElement) => el.validity.valueMissing)).toBe(true);
			await expect(page.getByText('Your response was recorded')).toHaveCount(0);

			await page.getByLabel('Full name').fill(`E2E Filled ${suffix}`);
			await page.getByLabel('Feedback').fill('filled by the E2E suite');
			// The switch's accessible name comes from HeadlessUI's label
			// registration, which can lag a render (a name-filtered locator then
			// waits forever); the role alone is unique on this form. Retry the
			// click on the checked state so a swallowed click is retried and an
			// already-checked switch is never toggled back off.
			const subscribe = page.getByRole('switch');
			await expect(async () => {
				if (!(await subscribe.isChecked())) await subscribe.click();
				await expect(subscribe).toBeChecked({ timeout: 2_000 });
			}).toPass({ timeout: 30_000 });
			// retried: a re-render can swallow the click; the form allows multiple responses
			await expect(async () => {
				await page.getByRole('button', { name: 'Send response' }).click();
				await expect(page.getByText('Your response was recorded')).toBeVisible({ timeout: 5_000 });
			}).toPass({ timeout: 30_000 });

			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/responses`);
			await expect(page.getByRole('heading', { name: /Form Responses/ })).toBeVisible();
			await expect(page.getByRole('table')).toBeVisible();
			await expect(page.getByText(`E2E Filled ${suffix}`)).toBeVisible();

			// the response notifies the form owner in-app (email is queued for the digest)
			const notifications = await (await owner.get(`/api/${fixtures.workspace.id}/notifications/all?limit=100`)).json();
			expect(notifications.data.docs.some((n: { link: string }) => n.link.includes(formId))).toBe(true);

			// the notification center lists it with the preferences card
			await page.goto(`/app/${fixtures.workspace.id}/notifications`);
			await expect(page.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();
			await expect(page.getByText(`New response to E2E Fill ${suffix}`).first()).toBeVisible();
			await expect(page.getByText('Notification settings')).toBeVisible();

			// the notification deep-links to the response that caused it
			await page
				.getByRole('link', { name: `New response to E2E Fill ${suffix}` })
				.first()
				.click();
			await expect(page).toHaveURL(new RegExp(`/forms/${formId}/responses\\?response=`));
			const deepLinked = page.getByRole('dialog');
			await expect(deepLinked.getByRole('heading', { name: 'Response details' })).toBeVisible();
			await expect(deepLinked.getByText(`E2E Filled ${suffix}`)).toBeVisible();
			await deepLinked.getByRole('button', { name: 'Close' }).click();

			// the toggler field makes the analytics page chart the response
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/analytics`);
			await expect(page.getByRole('heading', { name: /Form Analytics/ })).toBeVisible();
			await expect(page.locator('canvas').first()).toBeVisible();

			// the inbox detail shows the whole submission, takes notes, exports and deletes it
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/responses`);
			await page.getByRole('button', { name: 'View' }).first().click();
			const detail = page.getByRole('dialog');
			await expect(detail.getByRole('heading', { name: 'Response details' })).toBeVisible();
			await expect(detail.getByText(`E2E Filled ${suffix}`)).toBeVisible();
			await detail.getByLabel('Add note').fill('triaged by e2e');
			await detail.getByRole('button', { name: 'Add note' }).click();
			await expect(detail.getByText('triaged by e2e')).toBeVisible();

			const downloadPromise = page.waitForEvent('download');
			await detail.getByRole('button', { name: 'Export response' }).click();
			const download = await downloadPromise;
			expect(download.suggestedFilename()).toMatch(/\.csv$/);

			await detail.getByRole('button', { name: 'Delete response' }).first().click();
			await page.getByRole('dialog').last().getByRole('button', { name: 'Delete response' }).click();
			await expect(page.getByText('No responses')).toBeVisible();
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('shows the sample form responses page', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms/${fixtures.sampleFormId}/responses`);

		await expect(page.getByRole('heading', { name: /Form Responses/ })).toBeVisible();
		await expect(page.getByRole('table')).toBeVisible();
		const next = page.getByRole('button', { name: 'Next' });
		await expect(next).toBeEnabled();
		// responses paginate in local state, so retry only while page 2 is missing
		await expect(async () => {
			if ((await page.getByText(/Showing\s*11/).count()) === 0) await next.click();
			await expect(page.getByText(/Showing\s*11/)).toBeVisible({ timeout: 3_000 });
		}).toPass({ timeout: 30_000 });
	});
});

test.describe('rich field types', () => {
	test('@core fills multi-select, number, rating, hidden and file fields and reads them back', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Fields ${suffix}`,
			body: [
				{ id: 'e2e-section', name: 'sectionHeading', props: { text: `About you ${suffix}`, description: 'Tell us more' } },
				{ id: 'e2e-divider', name: 'divider', props: {} },
				{
					id: 'e2e-skills',
					name: 'multiSelectInput',
					props: {
						name: 'skills',
						label: 'Skills',
						allowOther: true,
						options: [
							{ name: 'options', value: 'go', label: 'Go' },
							{ name: 'options', value: 'ts', label: 'TypeScript' },
						],
					},
				},
				{ id: 'e2e-age', name: 'numberInput', props: { name: 'age', label: 'Age', min: 18, max: 99 } },
				{ id: 'e2e-guests', name: 'numberInput', props: { name: 'guests', label: 'Guests', min: 0, max: 10, required: true } },
				{ id: 'e2e-budget', name: 'numberInput', props: { name: 'budget', label: 'Budget' } },
				{ id: 'e2e-rating', name: 'ratingInput', props: { name: 'rating', label: 'Rating', max: 5 } },
				{ id: 'e2e-hidden', name: 'hiddenInput', props: { name: 'source', value: 'e2e' } },
				{ id: 'e2e-file', name: 'fileUploadInput', props: { name: 'resume', label: 'Resume' } },
			],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.getByText(`About you ${suffix}`)).toBeVisible();
			await expect(page.getByText('Tell us more')).toBeVisible();

			const multiSelect = page.locator('form button[aria-haspopup="listbox"]');
			for (const optionName of ['Go', 'TypeScript', 'Other']) {
				await expect(async () => {
					if (!(await page.getByRole('option', { name: optionName }).isVisible())) await multiSelect.click();
					await page.getByRole('option', { name: optionName }).click({ timeout: 2_000 });
				}).toPass({ timeout: 30_000 });
			}
			// the multiple listbox stays open after a pick and would keep focus
			await page.keyboard.press('Escape');
			await page.getByPlaceholder('Other').fill('Rust');

			await page.getByLabel('Age').fill('30');
			// zero is a valid required number, and an untouched optional number is omitted
			await page.getByLabel('Guests').fill('0');
			// the radio itself is visually hidden: click its wrapping label
			await page
				.locator('label')
				.filter({ has: page.getByRole('radio', { name: '4' }) })
				.click();
			await page.getByLabel('Resume').setInputFiles({ name: 'resume.txt', mimeType: 'text/plain', buffer: Buffer.from('hello from e2e') });

			// every active control must be valid before the click can submit
			expect(
				await page
					.locator('form')
					.first()
					.evaluate((node) => {
						const form = node as HTMLFormElement;
						return Array.from(form.elements)
							.filter((el) => 'willValidate' in el && (el as HTMLInputElement).willValidate && !(el as HTMLInputElement).checkValidity())
							.map((el) => `${(el as HTMLInputElement).name}:${(el as HTMLInputElement).validationMessage}`);
					})
			).toEqual([]);

			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			const answer = responses.data.docs[0].response;
			expect(answer.skills).toEqual(['go', 'ts', 'Rust']);
			expect(answer.age).toBe(30);
			expect(answer.guests).toBe(0);
			expect(answer.budget).toBeUndefined();
			expect(answer.rating).toBe(4);
			expect(answer.source).toBe('e2e');
			expect(answer.resume).toMatch(/^[0-9a-f-]{36}$/);

			// the uploaded file is downloadable from the response detail
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/responses`);
			await page.getByRole('button', { name: 'View' }).first().click();
			const downloadPromise = page.waitForEvent('download');
			await page.getByRole('link', { name: 'Download file' }).click();
			const download = await downloadPromise;
			expect(download.suggestedFilename()).toBe('resume.txt');
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('conditional logic and pages', () => {
	test('@core branches pages and shows, requires and submits fields conditionally', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Logic ${suffix}`,
			body: [
				{ id: 'e2e-kind', name: 'input', props: { name: 'kind', label: 'Kind', required: true } },
				{
					id: 'e2e-p1',
					name: 'pageBreak',
					props: {
						title: 'Step two',
						logic: {
							jumps: [
								{
									condition: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'kind', operator: 'equals', value: 'business' }] }] },
									target: 3,
								},
							],
						},
					},
				},
				{ id: 'e2e-personal', name: 'input', props: { name: 'personalNote', label: 'Personal note' } },
				{ id: 'e2e-p2', name: 'pageBreak', props: {} },
				{
					id: 'e2e-company',
					name: 'input',
					props: {
						name: 'company',
						label: 'Company',
						required: true,
						logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'kind', operator: 'equals', value: 'business' }] }] } },
					},
				},
				{
					id: 'e2e-reason',
					name: 'input',
					props: {
						name: 'reason',
						label: 'Reason',
						logic: { require: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'kind', operator: 'equals', value: 'business' }] }] } },
					},
				},
				{
					id: 'e2e-source',
					name: 'singleSelectInput',
					props: { name: 'source', label: 'Source', allowOther: true, options: [{ name: 'options', value: 'friend', label: 'Friend' }] },
				},
			],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.getByText('Page 1 of 3')).toBeVisible();

			// personal branch: the next page is the personal note, not the company page
			await page.getByLabel('Kind').fill('personal');
			// webkit occasionally drops the click: retry until the page changes
			await expect(async () => {
				if (!(await page.getByText('Page 2 of 3').isVisible())) await page.getByRole('button', { name: 'Next' }).click();
				await expect(page.getByText('Page 2 of 3')).toBeVisible({ timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
			await expect(page.getByLabel('Personal note')).toBeVisible();

			// business branch jumps over the personal page to the company page
			await page.getByRole('button', { name: 'Previous' }).click();
			await page.getByLabel('Kind').fill('business');
			await page.getByRole('button', { name: 'Next' }).click();
			await expect(page.getByLabel('Company')).toBeVisible();
			await expect(page.getByLabel('Personal note')).toBeHidden();
			await expect(page.getByText('Page 3 of 3')).toBeVisible();

			// conditional required fields block the submit
			await page.getByRole('button', { name: 'Send response' }).click();
			expect(await page.getByLabel('Company').evaluate((el: HTMLInputElement) => el.validity.valueMissing)).toBe(true);
			await page.getByLabel('Company').fill(`Acme ${suffix}`);
			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('"Reason" is a required field, it must have a value')).toBeVisible();
			await page.getByLabel('Reason').fill('expanding');

			// the Other option stores its free text as the answer
			const source = page.locator('form button[aria-haspopup="listbox"]');
			await source.click();
			await page.getByRole('option', { name: 'Other' }).click();
			await page.getByPlaceholder('Other').fill('a podcast');

			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			const answer = responses.data.docs[0].response;
			expect(answer.kind).toBe('business');
			expect(answer.company).toBe(`Acme ${suffix}`);
			expect(answer.reason).toBe('expanding');
			expect(answer.source).toBe('a podcast');
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('multi-page forms', () => {
	test('@core splits a long form into steps with progress and per-page navigation', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Pages ${suffix}`,
			body: [
				{ id: 'e2e-first', name: 'input', props: { name: 'first', label: 'First page field', required: true } },
				{ id: 'e2e-break-1', name: 'pageBreak', props: { title: 'Second step', nextText: 'Continue', previousText: 'Go back' } },
				{ id: 'e2e-second', name: 'input', props: { name: 'second', label: 'Second page field' } },
				{ id: 'e2e-break-2', name: 'pageBreak', props: { title: 'Third step' } },
				{ id: 'e2e-third', name: 'textareaInput', props: { name: 'third', label: 'Third page field' } },
			],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.getByText('Page 1 of 3')).toBeVisible();

			// a required field on the current page blocks advancing
			await page.getByRole('button', { name: 'Continue' }).click();
			expect(await page.getByLabel('First page field').evaluate((el: HTMLInputElement) => el.validity.valueMissing)).toBe(true);
			await page.getByLabel('First page field').fill('one');
			await page.getByRole('button', { name: 'Continue' }).click();

			await expect(page.getByText('Page 2 of 3')).toBeVisible();
			await expect(page.getByRole('heading', { name: 'Second step' })).toBeVisible();
			await expect(page.getByLabel('Second page field')).toBeVisible();

			// per-page previous text, and values survive navigation
			await page.getByRole('button', { name: 'Go back' }).click();
			await expect(page.getByText('Page 1 of 3')).toBeVisible();
			await expect(page.getByLabel('First page field')).toHaveValue('one');

			await page.getByRole('button', { name: 'Continue' }).click();
			await page.getByRole('button', { name: 'Next' }).click();
			await expect(page.getByText('Page 3 of 3')).toBeVisible();
			await expect(page.getByRole('heading', { name: 'Third step' })).toBeVisible();

			await page.getByLabel('Third page field').fill('three');
			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			expect(responses.data.docs[0].response).toMatchObject({ first: 'one', third: 'three' });
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('public form experience', () => {
	test('@core brands the public form and shows the custom thank-you message', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const logoUrl = 'https://bizmate.test/public/logo.png';
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Brand ${suffix}`,
			logoUrl,
			primaryColor: '#123456',
			thankYouMessage: `Thanks ${suffix}`,
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.locator(`img[src="${logoUrl}"]`)).toBeVisible();
			await expect(page.getByRole('button', { name: 'Send response' })).toHaveCSS('background-color', 'rgb(18, 52, 86)');

			await page.getByLabel('Full name').fill('Branded');
			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText(`Thanks ${suffix}`)).toBeVisible();
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('redirects to the configured URL after submit', async ({ page, fixtures, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const redirect = `${baseURL}/app/${fixtures.workspace.id}/forms?page=1`;
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Redirect ${suffix}`,
			redirectUrl: redirect,
			thankYouMessage: 'this message must not show',
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await page.getByLabel('Full name').fill('Redirect me');
			await page.getByRole('button', { name: 'Send response' }).click();
			await page.waitForURL(redirect);
			await expect(page.getByText('this message must not show')).toHaveCount(0);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('shares the form with a correct link, QR code and embed snippet', async ({ page, fixtures, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const title = `E2E Share ${suffix}`;
		const formId = await createForm(owner, fixtures.workspace.id, { title });

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
			const card = page.locator('div.relative.h-min', { hasText: title }).first();
			await card.getByRole('button', { name: 'Share Form' }).click();

			const dialog = page.getByRole('dialog');
			const url = `${baseURL}/app/${fixtures.workspace.id}/forms/${formId}`;
			await expect(dialog.locator('code')).toHaveText(url);
			await expect(dialog.locator('svg').first()).toBeVisible();
			await expect(dialog.locator('textarea')).toHaveValue(new RegExp(`<iframe src="${url}"`));
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('validation and abuse control', () => {
	test('@core enforces constraints, caps responses and blocks honeypot submissions', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Limits ${suffix}`,
			maxResponses: 1,
			body: [
				{ id: 'e2e-email', name: 'input', props: { name: 'email', label: 'Email', type: 'email' } },
				{ id: 'e2e-code', name: 'input', props: { name: 'code', label: 'Code', minLength: 3, pattern: '^[A-Z]+$' } },
				{ id: 'e2e-due', name: 'dateInput', props: { name: 'due', label: 'Due date' } },
			],
		});

		try {
			// backend constraints: the pattern mismatch is rejected even by a direct API call
			const invalid = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { code: 'abc' } },
			});
			expect(invalid.status()).toBe(400);

			// the honeypot is rejected before anything is stored
			const bot = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { code: 'ABC' }, _hp: 'filled by a bot' },
			});
			expect(bot.status()).toBe(400);

			// a real submission through the UI, including the date widget's value:
			// the picker starts empty, so the day is chosen explicitly
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await page.getByLabel('Email').fill(`limits-${suffix}@example.com`);
			await page.getByLabel('Code').fill('ABC');
			await page.getByRole('button', { name: 'Pick a date' }).click();
			await page.getByRole('listbox').getByRole('button', { name: '15', exact: true }).first().click();
			// selecting a day does not close the calendar popover
			await page.keyboard.press('Escape');
			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			const answer = responses.data.docs[0].response;
			expect(answer.code).toBe('ABC');
			expect(typeof answer.due).toBe('string');
			expect(Number.isNaN(new Date(answer.due).getTime())).toBe(false);

			// the response cap closes the form
			const capped = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { code: 'ABC' } },
			});
			expect(capped.status()).toBe(410);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core blocks a second response from the same email when enabled', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Email Once ${suffix}`,
			oneResponsePerEmail: true,
			body: [{ id: 'e2e-email', name: 'input', props: { name: 'email', label: 'Email', type: 'email' } }],
		});

		try {
			const submit = (data: Record<string, unknown>) =>
				owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, { data: { response: data } });

			expect((await submit({ email: 'once@example.com' })).status()).toBe(201);
			expect((await submit({ email: 'once@example.com' })).status()).toBe(409);
			expect((await submit({})).status()).toBe(400);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('response management', () => {
	test('@core resumes a saved draft after a reload and clears it on submit', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, { title: `E2E Draft ${suffix}` });

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			const draftSaved = page.waitForResponse(
				(response) => response.url().includes('/draft') && response.request().method() === 'POST' && response.ok()
			);
			await page.getByLabel('Full name').fill(`Draft ${suffix}`);
			await draftSaved;

			// an interruption (reload) restores the answers
			await page.reload();
			await expect(page.getByLabel('Full name')).toHaveValue(`Draft ${suffix}`);

			// submitting clears the draft, so the next visit starts empty
			await page.getByRole('button', { name: 'Send response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();
			await page.reload();
			await expect(page.getByLabel('Full name')).toHaveValue('');
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core reopens and updates the earlier response when the form allows edits', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Edit ${suffix}`,
			allowResponseUpdate: true,
			body: [{ id: 'e2e-name', name: 'input', props: { name: 'fullName', label: 'Full name' } }],
		});

		try {
			const first = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { fullName: 'first answer' } },
			});
			expect(first.status()).toBe(201);

			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}`);
			await expect(page.getByText('You are editing your earlier response')).toBeVisible();
			await expect(page.getByLabel('Full name')).toHaveValue('first answer');

			await page.getByLabel('Full name').fill('second answer');
			await page.getByRole('button', { name: 'Update response' }).click();
			await expect(page.getByText('Your response was recorded')).toBeVisible();

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			expect(responses.data.docs).toHaveLength(1);
			expect(responses.data.docs[0].response.fullName).toBe('second answer');
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core flags a repeated answer set as a duplicate', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Dupe ${suffix}`,
			body: [{ id: 'e2e-name', name: 'input', props: { name: 'fullName', label: 'Full name' } }],
		});

		try {
			const submit = () =>
				owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, { data: { response: { fullName: 'same answer' } } });
			expect((await submit()).status()).toBe(201);
			expect((await submit()).status()).toBe(201);

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			expect(responses.data.docs).toHaveLength(2);
			// newest first: it points at the response it repeats
			expect(responses.data.docs[0].duplicate_of).toBe(responses.data.docs[1].id);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});

	test('@core keeps one-response-per-email honest when a response is edited', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const member = await apiAs('member');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Edit Email ${suffix}`,
			allowResponseUpdate: true,
			oneResponsePerEmail: true,
			body: [{ id: 'e2e-email', name: 'input', props: { name: 'email', label: 'Email', type: 'email' } }],
		});

		try {
			const submit = (api: typeof owner, email: string) =>
				api.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, { data: { response: { email } } });

			expect((await submit(member, 'taken@example.com')).status()).toBe(201);
			expect((await submit(owner, 'owner@example.com')).status()).toBe(201);

			// editing the owner's response to the member's email must be refused
			expect((await submit(owner, 'taken@example.com')).status()).toBe(409);
			// a free email still updates the same response
			expect((await submit(owner, 'new@example.com')).status()).toBe(200);

			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/all`)).json();
			expect(responses.data.docs).toHaveLength(2);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('form analytics summary', () => {
	test('@core shows the summary numbers and per-question charts for responses', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Analytics ${suffix}`,
			body: [
				{ id: 'e2e-name', name: 'input', props: { name: 'fullName', label: 'Full name' } },
				{ id: 'e2e-rating', name: 'ratingInput', props: { name: 'rating', label: 'Rating', max: 5 } },
				{ id: 'e2e-skills', name: 'multiSelectInput', props: { name: 'skills', label: 'Skills', options: ['go', 'ts'] } },
			],
		});

		try {
			for (const answer of [
				{ fullName: 'first', rating: 4, skills: ['go'] },
				{ fullName: 'second', rating: 5, skills: ['go', 'ts'] },
			]) {
				const submit = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, { data: { response: answer } });
				expect(submit.status()).toBe(201);
			}

			const analysis = await (await owner.get(`/api/${fixtures.workspace.id}/forms/analysis/${formId}`)).json();
			expect(analysis.data.summary.responses).toBe(2);
			const skills = analysis.data.analysis.find((field: { name: string }) => field.name === 'skills');
			expect(skills.counts.go).toBe(2);
			expect(skills.counts.ts).toBe(1);
			const rating = analysis.data.analysis.find((field: { name: string }) => field.name === 'rating');
			expect(rating.counts['4']).toBe(1);
			expect(rating.counts['5']).toBe(1);

			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/analytics`);
			await expect(page.getByRole('heading', { name: /Form Analytics/ })).toBeVisible();
			await expect(page.getByText('Completion rate')).toBeVisible();
			await expect(page.getByText('Drop-off per question')).toBeVisible();
			await expect(page.getByText('No views yet').first()).toBeVisible();
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('form templates', () => {
	test('@core creates a form from a template', async ({ page, fixtures, apiAs }) => {
		const owner = await apiAs('owner');
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);
		await page.getByRole('button', { name: 'Templates' }).click();

		const dialog = page.getByRole('dialog');
		await expect(dialog.getByRole('heading', { name: 'Start from a template' })).toBeVisible();
		await dialog.getByRole('button', { name: /Job application/ }).click();
		await page.waitForURL(/\/forms\/[0-9a-f-]+\/designer/);
		const formId = page.url().match(/forms\/([0-9a-f-]+)\/designer/)![1];

		try {
			const form = await (await owner.get(`/api/${fixtures.workspace.id}/forms/one/${formId}`)).json();
			expect(form.data.title).toBe('Job application');
			expect(form.data.form_body.some((el: { name: string }) => el.name === 'fileUploadInput')).toBe(true);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('form designer UX', () => {
	test('@core duplicates an element, undoes/redoes and restores the autosaved draft', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Designer UX ${suffix}`,
			body: [{ id: 'e2e-name', name: 'input', props: { name: 'fullName', label: 'Full name' } }],
		});

		try {
			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/designer`);
			const fields = page.locator('input[name="fullName"]');
			await expect(fields).toHaveCount(1);

			// selecting the element exposes the sidebar actions
			await fields.first().click();
			await page.getByRole('button', { name: 'Duplicate', exact: true }).click();
			await expect(fields).toHaveCount(2);

			await page.getByRole('button', { name: 'Undo' }).click();
			await expect(fields).toHaveCount(1);

			await page.getByRole('button', { name: 'Redo' }).click();
			await expect(fields).toHaveCount(2);

			// a duplicated element keeps the same field name; rename it so the body validates
			await page.getByRole('textbox', { name: 'Name *' }).fill('fullName2');

			// the debounced autosave persists the draft on the server and survives a reload
			await expect(page.getByText('Saved', { exact: true })).toBeVisible();
			await page.reload();
			await expect(page.locator('input[name="fullName"]')).toHaveCount(1);
			await expect(page.locator('input[name="fullName2"]')).toHaveCount(1);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('file answer ownership', () => {
	test('@core attaches a file answer and purges it with its response', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const fileBody = [{ id: 'e2e-file', name: 'fileUploadInput', props: { name: 'resume', label: 'Resume' } }];
		const formA = await createForm(owner, fixtures.workspace.id, { title: `E2E File A ${suffix}`, body: fileBody });

		try {
			const presign = await owner.post(`/api/${fixtures.workspace.id}/forms/${formA}/upload-url`, {
				data: { name: 'resume.txt', content_type: 'text/plain', size: 5 },
			});
			expect(presign.status()).toBe(201);
			const upload = (await presign.json()).data as { asset_id: string; upload_url: string; headers: Record<string, string> };
			const put = await owner.put(upload.upload_url, { headers: upload.headers, data: 'hello' });
			expect(put.status()).toBe(200);
			const fileId = upload.asset_id;

			const ownForm = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formA}/submit`, {
				data: { response: { resume: fileId } },
			});
			expect(ownForm.status()).toBe(201);

			// the thumbnail worker reacts to the S3 upload event asynchronously
			await expect
				.poll(async () => (await owner.get(`/api/${fixtures.workspace.id}/forms/file/${fileId}/thumbnail`, { maxRedirects: 0 })).status(), {
					timeout: 30_000,
				})
				.toBe(302);

			// deleting the response removes its attachment
			const responses = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formA}/all`)).json();
			const responseId = responses.data.docs[0].id;
			await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formA}/${responseId}/delete`);
			expect((await owner.get(`/api/${fixtures.workspace.id}/forms/file/${fileId}`)).status()).toBe(404);
			expect((await owner.get(`/api/${fixtures.workspace.id}/forms/file/${fileId}/thumbnail`, { maxRedirects: 0 })).status()).toBe(404);
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formA);
		}
	});
});

test.describe('response triage', () => {
	test('@core triages a response: status, assignee and scheduling from a date answer', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formId = await createForm(owner, fixtures.workspace.id, {
			title: `E2E Triage ${suffix}`,
			body: [...sampleFormBody, { id: 'e2e-date', name: 'dateInput', props: { name: 'dueDate', label: 'Due date' } }],
		});

		try {
			const submit = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { fullName: 'Triage Me', feedback: 'needs follow-up', subscribe: false, dueDate: '2026-12-20T10:00:00Z' } },
			});
			expect(submit.status()).toBe(201);
			const responseId = (await submit.json()).data as string;

			await page.goto(`/app/${fixtures.workspace.id}/forms/${formId}/responses`);
			await page.getByRole('button', { name: 'View' }).first().click();
			const detail = page.getByRole('dialog');
			await expect(detail.getByRole('heading', { name: 'Response details' })).toBeVisible();

			// retried: a re-render can swallow the pill click; the pressed state comes
			// from the refetched response, so it only shows once the save landed
			const reviewed = detail.getByRole('button', { name: 'Reviewed' });
			await expect(async () => {
				if ((await reviewed.getAttribute('aria-pressed')) !== 'true') await reviewed.click();
				await expect(reviewed).toHaveAttribute('aria-pressed', 'true', { timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
			await detail.getByRole('button', { name: /Assignee/ }).click();
			await page.getByRole('option', { name: fixtures.users.owner.name, exact: true }).click();

			// the date answer can be scheduled into the calendar
			await detail.getByRole('button', { name: 'Schedule to calendar' }).click();
			const scheduleModal = page.getByRole('dialog').last();
			await scheduleModal.getByRole('button', { name: 'Save' }).click();
			await expect(page.getByText('Calendar event created successfully')).toBeVisible();

			await expect(async () => {
				const saved = await (await owner.get(`/api/${fixtures.workspace.id}/forms/response/${formId}/${responseId}`)).json();
				expect(saved.data.status).toBe('reviewed');
				expect(saved.data.assignee_id).toBe(fixtures.users.owner.id);
			}).toPass({ timeout: 15_000 });
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});

test.describe('response notifications', () => {
	test('@core emails the owner a digest when a form with response emails gets a response', async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const formTitle = `E2E Notify ${suffix}`;
		const formId = await createForm(owner, fixtures.workspace.id, { title: formTitle, sendResponseEmail: true });

		try {
			const submit = await owner.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { fullName: 'Notify Me', feedback: 'email me', subscribe: false } },
			});
			expect(submit.status()).toBe(201);

			// the digest worker batches queued notification emails every 30s
			await expect
				.poll(async () => mailBodyTo(fixtures.users.owner.email, new RegExp(formTitle)), {
					timeout: 60_000,
					message: 'no response digest email delivered to the owner',
				})
				.toBeTruthy();
		} finally {
			await deleteForm(owner, fixtures.workspace.id, formId);
		}
	});
});
