import { registerUser } from './accounts';
import { expect, test, uniqueSuffix, waitForSettled } from './fixtures';
import { createForm, deleteForm } from './formFactory';
import { tokenFromMailbox } from './mailbox';
import type { APIRequestContext, Page } from '@playwright/test';

async function openWorkflows(page: Page, workspaceId: string) {
	await page.goto(`/app/${workspaceId}/workflows`);
	await expect(page.getByRole('heading', { name: 'Workflows', exact: true })).toBeVisible();
}

// the builder is a page now; the `main` locator keeps the old dialog-scoped reads working
async function openNewWorkflow(page: Page, workspaceId: string) {
	await openWorkflows(page, workspaceId);
	await page.getByRole('button', { name: 'New workflow' }).first().click();
	await page.waitForURL('**/workflows/new');
	const builder = page.locator('main');
	await waitForSettled(builder.getByRole('heading', { name: 'New workflow' }));
	return builder;
}

function workflowBody(name: string) {
	return {
		name,
		description: '',
		enabled: false,
		trigger_type: 'manual',
		trigger_config: {},
		conditions: { match: 'all', groups: [] },
		actions: [{ type: 'notify', config: { title: '' } }],
	};
}

async function findWorkflowId(api: APIRequestContext, workspaceId: string, name: string) {
	const response = await api.get(`/api/${workspaceId}/workflows/all?limit=50&search=${encodeURIComponent(name)}`);
	const body = await response.json();
	return (body.data.docs as Array<{ id: string; name: string }>).find((doc) => doc.name === name)?.id as string | undefined;
}

async function deleteWorkflow(api: APIRequestContext, workspaceId: string, id?: string) {
	if (id) await api.post(`/api/${workspaceId}/workflows/delete/${id}`);
}

type WorkflowRun = {
	id: string;
	status: string;
	trigger_type: string;
	trigger_payload: Record<string, unknown> | null;
	action_log: Array<{ index: number; type: string; output?: Record<string, unknown> | null }> | null;
};

// Conditions keep a workflow pinned to the one object its test created: the
// workspace and its enabled workflows are shared by every parallel test.
function conditionOn(field: string, value: string) {
	return { match: 'all', groups: [{ match: 'all', conditions: [{ field, operator: 'equals', value }] }] };
}

async function listWorkflowRuns(api: APIRequestContext, workspaceId: string, workflowId: string) {
	const response = await api.get(`/api/${workspaceId}/workflows/runs/all?workflow_id=${workflowId}&limit=10`);
	expect(response.ok(), 'runs should be listable').toBeTruthy();
	return (await response.json()).data.docs as WorkflowRun[];
}

// Polls a freshly created workflow's run history until its first run reaches a
// terminal status. Every caller creates the workflow itself, so runs[0] is its own.
async function waitForRun(api: APIRequestContext, workspaceId: string, workflowId: string, timeout = 30_000) {
	let run: WorkflowRun | undefined;
	await expect
		.poll(
			async () => {
				run = (await listWorkflowRuns(api, workspaceId, workflowId))[0];
				return run?.status;
			},
			{ timeout }
		)
		.toMatch(/^(success|failed|skipped|canceled)$/);
	return run as WorkflowRun;
}

async function waitForSuccessfulRun(api: APIRequestContext, workspaceId: string, workflowId: string, timeout = 30_000) {
	const run = await waitForRun(api, workspaceId, workflowId, timeout);
	expect(run.status, `run did not succeed: ${JSON.stringify(run)}`).toBe('success');
	return run;
}

function actionOutput(run: WorkflowRun, type: string) {
	return (run.action_log ?? []).find((entry) => entry.type === type)?.output ?? {};
}

test.describe('workflows', () => {
	test('@core default roles can open workflows: admin writes, viewer reads', async ({ pageAs, fixtures }) => {
		const admin = await pageAs('admin');
		await openWorkflows(admin, fixtures.workspace.id);
		await expect(admin.getByRole('heading', { name: 'Unauthorized' })).toHaveCount(0);
		await expect(admin.getByRole('button', { name: 'New workflow' }).first()).toBeVisible();

		const viewer = await pageAs('viewer');
		await openWorkflows(viewer, fixtures.workspace.id);
		await expect(viewer.getByRole('heading', { name: 'Unauthorized' })).toHaveCount(0);
		await expect(viewer.getByRole('button', { name: 'New workflow' })).toHaveCount(0);
	});

	test('@core creates, toggles, runs and inspects a workflow', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E workflow ${suffix}`;
		const page = await pageAs('owner');
		const api = await apiAs('owner');
		let id: string | undefined;
		try {
			const dialog = await openNewWorkflow(page, fixtures.workspace.id);

			// a new workflow starts manual, and nothing can be saved while invalid
			await expect(dialog.getByRole('button', { name: /Starts when/ })).toContainText('Manual run only');
			await expect(dialog.getByRole('button', { name: 'Create', exact: true })).toBeDisabled();

			await dialog.getByLabel(/^Name/).fill(name);
			await dialog.getByRole('button', { name: 'Add action' }).click();
			await dialog.getByRole('button', { name: 'Create', exact: true }).click();
			await expect(page.getByText(name, { exact: true })).toBeVisible();

			id = await findWorkflowId(api, fixtures.workspace.id, name);
			expect(id, 'created workflow should be listed').toBeTruthy();

			// disable from the card, and it stays disabled after a reload
			const header = page.getByText(name, { exact: true }).locator('..');
			await header.getByRole('checkbox').click();
			await expect(page.getByText(name, { exact: true }).locator('..').getByRole('checkbox')).not.toBeChecked();
			await page.reload();
			await expect(page.getByText(name, { exact: true })).toBeVisible();
			const reloadedHeader = page.getByText(name, { exact: true }).locator('..');
			await expect(reloadedHeader.getByRole('checkbox')).not.toBeChecked();
			await reloadedHeader.getByRole('checkbox').click();
			await expect(page.getByText(name, { exact: true }).locator('..').getByRole('checkbox')).toBeChecked();

			// run it by hand and follow the toast into the history
			const card = page.getByText(name, { exact: true }).locator('../..');
			await card.getByRole('button', { name: 'Run now' }).click();
			await expect(page.getByText('Workflow run started')).toBeVisible();
			// the card counters refresh from the run mutation, without a manual reload
			await expect(card.getByText('Runs: 1')).toBeVisible({ timeout: 30_000 });
			await page.getByRole('button', { name: 'View run' }).click();

			const drawer = page.getByRole('dialog');
			await expect(drawer.getByRole('heading', { name: 'Run history' })).toBeVisible();
			await expect(drawer.getByText('Manual', { exact: true }).first()).toBeVisible();

			// once the run finished, a successful run must not offer Retry
			await expect
				.poll(
					async () => {
						const runs = await (await api.get(`/api/${fixtures.workspace.id}/workflows/runs/all?workflow_id=${id}&limit=5`)).json();
						return (runs.data.docs as Array<{ status: string }>).some((run) => run.status === 'success');
					},
					{ timeout: 30_000 }
				)
				.toBe(true);
			await drawer.getByRole('button', { name: /Status/ }).click();
			await page.getByRole('option', { name: 'Success', exact: true }).click();
			await drawer.getByRole('button').filter({ hasText: 'Manual' }).first().click();
			await expect(drawer.getByRole('button', { name: 'Retry run' })).toHaveCount(0);
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core templates open a prefilled builder instead of creating a workflow', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		await openWorkflows(page, fixtures.workspace.id);
		await page.getByRole('button', { name: 'Templates' }).first().click();
		const gallery = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Workflow templates' }) });
		await waitForSettled(gallery.getByRole('heading', { name: 'Workflow templates' }));

		// the first card's heading is its template name (category headings are
		// also headings, so read it from the card that owns the button)
		const useTemplate = gallery.getByRole('button', { name: 'Use template' }).first();
		const templateName = await useTemplate.locator('../..').getByRole('heading').textContent();
		await useTemplate.click();

		await page.waitForURL('**/workflows/new?template=*');
		const builder = page.locator('main');
		await waitForSettled(builder.getByRole('heading', { name: 'New workflow' }));
		await expect(builder.getByLabel(/^Name/)).toHaveValue(templateName ?? '');

		// nothing was created yet, and a clean builder leaves without a prompt
		await builder.getByRole('button', { name: 'Cancel' }).click();
		await page.waitForURL('**/workflows');
	});

	test('@core closing a dirty builder asks before discarding', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		const dialog = await openNewWorkflow(page, fixtures.workspace.id);

		await dialog.getByLabel(/^Name/).fill('Draft that should survive');
		await dialog.getByRole('button', { name: 'Cancel' }).click();

		const confirm = page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' });
		const confirmHeading = page.getByRole('heading', { name: 'Discard this workflow?' });
		// the dialog root itself has no box (its children are fixed): assert its content
		await expect(confirmHeading).toBeVisible();
		// closing during the enter animation leaves the dialog stuck open in
		// WebKit, making the page inert: wait until the panel stops moving
		await waitForSettled(confirmHeading);
		await confirm.getByRole('button', { name: 'Keep editing' }).click();
		await expect(confirmHeading).toBeHidden();
		await expect(dialog.getByLabel(/^Name/)).toHaveValue('Draft that should survive');

		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await expect(confirmHeading).toBeVisible();
		await waitForSettled(confirmHeading);
		await confirm.getByRole('button', { name: 'Discard', exact: true }).click();
		await page.waitForURL('**/workflows');
	});

	test('@core the edit page opens an existing workflow', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E edit ${suffix}`;
		const api = await apiAs('owner');
		let id: string | undefined;
		try {
			id = await createWorkflow(api, fixtures.workspace.id, workflowBody(name));
			const page = await pageAs('owner');
			await openWorkflows(page, fixtures.workspace.id);
			const card = page.getByText(name, { exact: true }).locator('../..');
			await card.getByRole('button', { name: 'Edit workflow' }).click();

			await page.waitForURL(`**/workflows/${id}`);
			const builder = page.locator('main');
			await expect(builder.getByRole('heading', { name: 'Edit workflow' })).toBeVisible();
			await expect(builder.getByLabel(/^Name/)).toHaveValue(name);

			await builder.getByRole('button', { name: 'Cancel' }).click();
			await page.waitForURL('**/workflows');
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core schedule trigger keeps its config across type switches and previews the next run', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		const dialog = await openNewWorkflow(page, fixtures.workspace.id);

		const chooseTrigger = async (label: string) => {
			await dialog.getByRole('button', { name: /Starts when/ }).click();
			await page.getByRole('option', { name: label, exact: true }).click();
		};

		await chooseTrigger('On a schedule');
		await dialog.getByRole('button', { name: /Repeat/ }).click();
		await page.getByRole('option', { name: 'Daily', exact: true }).click();
		await dialog.getByLabel('At', { exact: true }).fill('18:30');
		await expect(dialog.getByText(/Next run:/)).toBeVisible();

		await chooseTrigger('Manual run only');
		await chooseTrigger('On a schedule');
		await expect(dialog.getByRole('button', { name: /Repeat/ })).toContainText('Daily');
		await expect(dialog.getByLabel('At', { exact: true })).toHaveValue('18:30');

		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' }).getByRole('button', { name: 'Discard', exact: true }).click();
		await page.waitForURL('**/workflows');
	});

	test('@core searches the workflow list', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const alpha = `Alpha ${suffix}`;
		const beta = `Beta ${suffix}`;
		const api = await apiAs('owner');
		const created: string[] = [];
		try {
			for (const name of [alpha, beta]) {
				const response = await api.post(`/api/${fixtures.workspace.id}/workflows/create`, { data: workflowBody(name) });
				created.push((await response.json()).data.id);
			}
			const page = await pageAs('owner');
			await openWorkflows(page, fixtures.workspace.id);

			await page.getByPlaceholder('Search workflows').fill(suffix);
			await expect(page.getByText(alpha, { exact: true })).toBeVisible();
			await expect(page.getByText(beta, { exact: true })).toBeVisible();

			await page.getByPlaceholder('Search workflows').fill(alpha);
			await expect(page.getByText(alpha, { exact: true })).toBeVisible();
			await expect(page.getByText(beta, { exact: true })).toHaveCount(0);

			await page.getByRole('button', { name: 'Reset', exact: true }).click();
			await expect(page.getByText(beta, { exact: true })).toBeVisible();
		} finally {
			for (const id of created) await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core explains an unmatched test run and blocks an empty condition', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		const dialog = await openNewWorkflow(page, fixtures.workspace.id);
		await dialog.getByLabel(/^Name/).fill('E2E condition test');

		// an empty condition field is a builder error, not a server toast
		await dialog.getByRole('button', { name: 'Add condition group' }).click();
		await expect(dialog.getByText('Field is required')).toBeVisible();
		await expect(dialog.getByRole('button', { name: 'Create', exact: true })).toBeDisabled();

		await dialog.locator('input[name="field-0-0"]').fill('event');
		await dialog.locator('input[name="value-0-0"]').fill('nope');
		await dialog.getByRole('button', { name: 'Add action' }).click();

		// a failing condition is explained with its field, operator, expected and actual value
		await dialog.getByRole('button', { name: 'Run test' }).click();
		await expect(dialog.getByText('Conditions did not match')).toBeVisible();
		await expect(dialog.getByText('event equals "nope" → "created"')).toBeVisible();

		await dialog.locator('input[name="value-0-0"]').fill('created');
		await dialog.getByRole('button', { name: 'Run test' }).click();
		await expect(dialog.getByText('Conditions matched')).toBeVisible();
		// the result names the action in human form; the raw config stays behind a disclosure
		await expect(dialog.getByText('1. Send a notification')).toBeVisible();
		await expect(dialog.getByText('Raw config')).toBeVisible();
		// the graph disclosure also has a <pre>; scope to the Raw config one
		await expect(dialog.locator('details').filter({ hasText: 'Raw config' }).locator('pre')).toBeHidden();

		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' }).getByRole('button', { name: 'Discard', exact: true }).click();
	});

	test('@core branch conditions suggest the trigger fields', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		const dialog = await openNewWorkflow(page, fixtures.workspace.id);
		await dialog.getByLabel(/^Name/).fill('E2E branch suggestions');
		// the suggestions come from the trigger payload fields: use a form trigger
		await dialog.locator('#trigger').click();
		await page.getByRole('option', { name: 'Form response', exact: true }).click();

		await dialog.getByRole('button', { name: 'Add action' }).click();
		await dialog.locator('#action-type-0').click();
		await page.getByRole('option', { name: 'Branch on a condition', exact: true }).click();

		// the branch starts with no condition rows: add a group inside it (the last
		// "Add condition group" belongs to the nested editor)
		await dialog.getByRole('button', { name: 'Add condition group' }).last().click();

		// the condition editor nested in the branch gets the same datalist as the top level
		const field = dialog.locator('input[name="field-0-0"]');
		await expect(field).toBeVisible();
		expect(await field.getAttribute('list')).toBeTruthy();
		const suggestions = await dialog.locator('datalist option').evaluateAll((options) => options.map((option) => option.getAttribute('value')));
		expect(suggestions).toEqual(expect.arrayContaining(['response', 'form_id', 'event']));

		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' }).getByRole('button', { name: 'Discard', exact: true }).click();
	});

	test('@core a failed run shows on the card and is retryable from history', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E failing ${suffix}`;
		const api = await apiAs('owner');
		let id: string | undefined;
		try {
			id = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(name),
				enabled: true,
				// an empty title fails immediately and is not retried; a webhook
				// failure would spend minutes in retry backoff before "failed"
				actions: [{ type: 'create_task', config: { title: '' } }],
			});
			const run = await api.post(`/api/${fixtures.workspace.id}/workflows/${id}/run`);
			expect(run.ok()).toBeTruthy();

			await expect
				.poll(
					async () => {
						const runs = await (await api.get(`/api/${fixtures.workspace.id}/workflows/runs/all?workflow_id=${id}&limit=5`)).json();
						return (runs.data.docs as Array<{ status: string }>)[0]?.status;
					},
					{ timeout: 60_000 }
				)
				.toBe('failed');

			const page = await pageAs('owner');
			await openWorkflows(page, fixtures.workspace.id);
			const card = page.getByText(name, { exact: true }).locator('../..');
			// the failure is visible without opening the drawer: status, count and error
			await expect(card.getByText('Last run: Failed')).toBeVisible();
			await expect(card.getByText('Runs: 1')).toBeVisible();
			await expect(card.locator('div.text-danger[title]')).toBeVisible();

			await card.getByRole('button', { name: 'History' }).click();
			const drawer = page.getByRole('dialog');
			await expect(drawer.getByRole('heading', { name: 'Run history' })).toBeVisible();
			// retried: a re-render can swallow the toggle click
			const failedRun = drawer.getByRole('button', { name: /Failed/ }).first();
			await expect(async () => {
				if ((await failedRun.getAttribute('aria-expanded')) !== 'true') await failedRun.click();
				await expect(failedRun).toHaveAttribute('aria-expanded', 'true', { timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
			await expect(drawer.getByText('Trigger data')).toBeVisible();

			// retrying a failed run warns before repeating its side effects
			await drawer.getByRole('button', { name: 'Retry run' }).click();
			await expect(drawer.getByText('Retrying runs the actions again and can repeat their side effects.')).toBeVisible();
			await drawer.getByRole('button', { name: 'Cancel' }).click();
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core filters the global run history by workflow', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const ran = `E2E history ran ${suffix}`;
		const idle = `E2E history idle ${suffix}`;
		const api = await apiAs('owner');
		const ids: string[] = [];
		try {
			ids.push(await createWorkflow(api, fixtures.workspace.id, workflowBody(ran)));
			ids.push(await createWorkflow(api, fixtures.workspace.id, workflowBody(idle)));
			const run = await api.post(`/api/${fixtures.workspace.id}/workflows/${ids[0]}/run`);
			expect(run.ok()).toBeTruthy();

			const page = await pageAs('owner');
			await openWorkflows(page, fixtures.workspace.id);
			await page.getByRole('button', { name: 'Run history' }).click();
			const drawer = page.getByRole('dialog');
			await expect(drawer.getByRole('heading', { name: 'Run history' })).toBeVisible();

			await drawer.locator('#workflow').click();
			await page.getByRole('option', { name: idle, exact: true }).click();
			await expect(drawer.getByText('No runs yet.')).toBeVisible();

			await drawer.locator('#workflow').click();
			await page.getByRole('option', { name: ran, exact: true }).click();
			await expect(drawer.getByText('No runs yet.')).toHaveCount(0);
			await expect(drawer.getByText('Manual', { exact: true }).first()).toBeVisible();
		} finally {
			for (const id of ids) await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core cards show the trigger config and a singular action count', async ({ pageAs, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E card ${suffix}`;
		const api = await apiAs('owner');
		let id: string | undefined;
		try {
			id = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(name),
				trigger_type: 'form_response',
				trigger_config: { form_id: fixtures.sampleFormId, event: 'created' },
			});
			const page = await pageAs('owner');
			await openWorkflows(page, fixtures.workspace.id);
			const card = page.getByText(name, { exact: true }).locator('../..');
			// the card names the form and the activity, not only the trigger type
			await expect(card.getByText(/^Form response · .+ · Created · 1 action$/)).toBeVisible();
			await expect(card.getByText(/1 actions/)).toHaveCount(0);
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, id);
		}
	});

	test('@core an empty workspace offers create and templates', async ({ pageAs, apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const created = await owner.post('/api/auth/workspaces/create', { data: { name: `E2E Empty ${suffix}`, color: '#123456', description: '' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;

		try {
			const page = await pageAs('owner');
			await page.goto(`/app/${workspaceId}/workflows`);
			await expect(page.getByRole('heading', { name: 'No workflows yet' })).toBeVisible();
			await expect(page.getByText('Create one from scratch or start from a ready-made template.')).toBeVisible();
			await expect(page.getByRole('button', { name: 'New workflow' }).first()).toBeVisible();
			await page.getByRole('button', { name: 'Browse templates' }).click();
			await expect(page.getByRole('heading', { name: 'Workflow templates' })).toBeVisible();
		} finally {
			await owner.post(`/api/auth/${workspaceId}/workspace/delete`, { data: { password: fixtures.password } });
		}
	});

	test('@core the template gallery shows an error with retry, then an empty state', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		// the gallery is mounted (and fetches) with the page, so intercept before navigating
		await page.route('**/workflows/templates/all*', (route) =>
			route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ success: false, message: 'boom' }) })
		);
		await openWorkflows(page, fixtures.workspace.id);
		await page.getByRole('button', { name: 'Templates' }).first().click();
		const gallery = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Workflow templates' }) });
		await expect(gallery.getByText('Could not load the templates.')).toBeVisible();

		await page.unroute('**/workflows/templates/all*');
		await page.route('**/workflows/templates/all*', (route) =>
			route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
		);
		await gallery.getByRole('button', { name: 'Try again' }).click();
		await expect(gallery.getByText('No templates available yet.')).toBeVisible();
	});

	test('@core a task event starts its workflow', async ({ apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const title = `E2E trigger task ${suffix}`;
		const api = await apiAs('owner');
		let workflowId: string | undefined;
		try {
			workflowId = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(`E2E task trigger ${suffix}`),
				enabled: true,
				trigger_type: 'task',
				trigger_config: { event: 'created' },
				conditions: conditionOn('title', title),
			});
			const created = await api.post(`/api/${fixtures.workspace.id}/tasks/create`, { data: { title } });
			expect(created.ok(), 'task should be created').toBeTruthy();

			const run = await waitForSuccessfulRun(api, fixtures.workspace.id, workflowId);
			expect(run.trigger_type).toBe('task');
			expect(run.trigger_payload?.title).toBe(title);
			await api.post(`/api/${fixtures.workspace.id}/tasks/delete/${run.trigger_payload?.task_id}`);
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, workflowId);
		}
	});

	test('@core a calendar event starts its workflow', async ({ apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E trigger event ${suffix}`;
		const api = await apiAs('owner');
		let workflowId: string | undefined;
		try {
			workflowId = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(`E2E calendar trigger ${suffix}`),
				enabled: true,
				trigger_type: 'calendar_event',
				trigger_config: { event: 'created' },
				conditions: conditionOn('name', name),
			});
			const start = new Date(Date.now() + 60 * 60 * 1000);
			const end = new Date(start.getTime() + 30 * 60 * 1000);
			const created = await api.post(`/api/${fixtures.workspace.id}/calendar/create`, {
				data: { name, description: '', start_time: start.toISOString(), end_time: end.toISOString() },
			});
			expect(created.ok(), 'event should be created').toBeTruthy();

			const run = await waitForSuccessfulRun(api, fixtures.workspace.id, workflowId);
			expect(run.trigger_type).toBe('calendar_event');
			expect(run.trigger_payload?.name).toBe(name);
			await api.post(`/api/${fixtures.workspace.id}/calendar/delete/${run.trigger_payload?.event_id}`);
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, workflowId);
		}
	});

	test('@core a form response starts its workflow', async ({ apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const api = await apiAs('owner');
		let workflowId: string | undefined;
		let formId: string | undefined;
		try {
			formId = await createForm(api, fixtures.workspace.id, { title: `E2E trigger form ${suffix}` });
			workflowId = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(`E2E form trigger ${suffix}`),
				enabled: true,
				trigger_type: 'form_response',
				trigger_config: { event: 'created', form_id: formId },
			});
			const submitted = await api.post(`/api/${fixtures.workspace.id}/forms/response/${formId}/submit`, {
				data: { response: { fullName: `E2E ${suffix}` } },
			});
			expect(submitted.status(), 'response should be created').toBe(201);

			const run = await waitForSuccessfulRun(api, fixtures.workspace.id, workflowId);
			expect(run.trigger_type).toBe('form_response');
			expect(run.trigger_payload?.form_id).toBe(formId);
			expect((run.trigger_payload?.response as Record<string, unknown> | undefined)?.fullName).toBe(`E2E ${suffix}`);
		} finally {
			if (formId) await deleteForm(api, fixtures.workspace.id, formId);
			await deleteWorkflow(api, fixtures.workspace.id, workflowId);
		}
	});

	test('@core accepting an invite starts the invite and user-joined workflows', async ({ apiAs, baseURL, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-workflow-invite-${suffix}@bizmate.test`;
		const owner = await apiAs('owner');
		const workflowIds: string[] = [];
		try {
			const sent = await owner.post(`/api/auth/${fixtures.workspace.id}/invites/send`, { data: { email } });
			expect(sent.ok(), 'invite should be sent').toBeTruthy();
			const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);

			// one acceptance emits both events, so each trigger gets its own workflow
			workflowIds.push(
				await createWorkflow(owner, fixtures.workspace.id, {
					...workflowBody(`E2E invite accepted ${suffix}`),
					enabled: true,
					trigger_type: 'invite_accepted',
					conditions: conditionOn('email', email),
				})
			);
			workflowIds.push(
				await createWorkflow(owner, fixtures.workspace.id, {
					...workflowBody(`E2E user joined ${suffix}`),
					enabled: true,
					trigger_type: 'user_joined',
					conditions: conditionOn('email', email),
				})
			);

			const invitee = await registerUser(baseURL, { name: `E2E Workflow Invitee ${suffix}`, email, password: fixtures.password });
			const inviteeApi = await apiAs(invitee.state);
			const pending = (await (await inviteeApi.get('/api/auth/invites/all')).json()).data as Array<{ invite_id: string; email: string }>;
			const invite = pending.find((candidate) => candidate.email === email);
			expect(invite, 'the invite should be pending for the invitee').toBeTruthy();
			const accepted = await inviteeApi.post('/api/auth/invites/respond', { data: { inviteId: invite?.invite_id, accepted: true, token } });
			expect(accepted.ok(), 'invite should be accepted').toBeTruthy();

			const inviteRun = await waitForSuccessfulRun(owner, fixtures.workspace.id, workflowIds[0]);
			expect(inviteRun.trigger_type).toBe('invite_accepted');
			const joinedRun = await waitForSuccessfulRun(owner, fixtures.workspace.id, workflowIds[1]);
			expect(joinedRun.trigger_type).toBe('user_joined');
			expect(joinedRun.trigger_payload?.user_id).toBe(invitee.id);
		} finally {
			for (const id of workflowIds) await deleteWorkflow(owner, fixtures.workspace.id, id);
		}
	});

	test('@core a schedule trigger fires on the worker tick', async ({ apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const api = await apiAs('owner');
		let workflowId: string | undefined;
		try {
			workflowId = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(`E2E schedule trigger ${suffix}`),
				enabled: true,
				trigger_type: 'schedule',
				trigger_config: { mode: 'interval', interval_minutes: 5 },
			});
			// the scheduler ticks every 30 seconds; an interval workflow with no
			// previous run is due on the first tick after it exists
			const run = await waitForSuccessfulRun(api, fixtures.workspace.id, workflowId, 60_000);
			expect(run.trigger_type).toBe('schedule');
			expect(run.trigger_payload?.scheduled_at).toBeTruthy();
		} finally {
			await deleteWorkflow(api, fixtures.workspace.id, workflowId);
		}
	});

	test('@core an action output is available to later steps', async ({ apiAs, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const api = await apiAs('owner');
		let workflowId: string | undefined;
		let taskId: string | undefined;
		try {
			workflowId = await createWorkflow(api, fixtures.workspace.id, {
				...workflowBody(`E2E step output ${suffix}`),
				enabled: true,
				actions: [
					{ type: 'notify', config: { title: 'first step' } },
					{ type: 'create_task', config: { title: `step-{{steps.1.notified}}-${suffix}` } },
				],
			});
			const started = await api.post(`/api/${fixtures.workspace.id}/workflows/${workflowId}/run`);
			expect(started.ok(), 'run should start').toBeTruthy();

			const run = await waitForSuccessfulRun(api, fixtures.workspace.id, workflowId);
			const task = actionOutput(run, 'create_task');
			expect(task.title).toBe(`step-1-${suffix}`);
			taskId = String(task.task_id ?? '');
		} finally {
			if (taskId) await api.post(`/api/${fixtures.workspace.id}/tasks/delete/${taskId}`);
			await deleteWorkflow(api, fixtures.workspace.id, workflowId);
		}
	});
});

async function createWorkflow(api: APIRequestContext, workspaceId: string, body: Record<string, unknown>) {
	const response = await api.post(`/api/${workspaceId}/workflows/create`, { data: body });
	expect(response.ok()).toBeTruthy();
	return (await response.json()).data.id as string;
}
