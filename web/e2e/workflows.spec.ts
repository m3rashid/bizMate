import { expect, test, uniqueSuffix, waitForSettled } from './fixtures';
import type { APIRequestContext, Page } from '@playwright/test';

async function openWorkflows(page: Page, workspaceId: string) {
	await page.goto(`/app/${workspaceId}/workflows`);
	await expect(page.getByRole('heading', { name: 'Workflows', exact: true })).toBeVisible();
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
			await openWorkflows(page, fixtures.workspace.id);
			await page.getByRole('button', { name: 'New workflow' }).first().click();
			const dialog = page.getByRole('dialog');
			await waitForSettled(dialog.getByRole('heading', { name: 'New workflow' }));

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

		const templateName = await gallery.getByRole('heading').nth(1).textContent();
		await gallery.getByRole('button', { name: 'Use template' }).first().click();

		const builder = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'New workflow' }) });
		await expect(builder.getByRole('heading', { name: 'New workflow' })).toBeVisible();
		await expect(builder.getByLabel(/^Name/)).toHaveValue(templateName ?? '');

		// nothing was created yet, and a clean builder closes without a prompt
		await builder.getByRole('button', { name: 'Cancel' }).click();
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('@core closing a dirty builder asks before discarding', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		await openWorkflows(page, fixtures.workspace.id);
		await page.getByRole('button', { name: 'New workflow' }).first().click();
		const dialog = page.getByRole('dialog');
		await waitForSettled(dialog.getByRole('heading', { name: 'New workflow' }));

		await dialog.getByLabel(/^Name/).fill('Draft that should survive');
		await dialog.getByRole('button', { name: 'Cancel' }).click();

		const confirm = page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' });
		// the dialog root itself has no box (its children are fixed): assert its content
		await expect(page.getByRole('heading', { name: 'Discard this workflow?' })).toBeVisible();
		await confirm.getByRole('button', { name: 'Keep editing' }).click();
		await expect(dialog.getByLabel(/^Name/)).toHaveValue('Draft that should survive');

		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await page.getByRole('dialog').filter({ hasText: 'Discard this workflow?' }).getByRole('button', { name: 'Discard', exact: true }).click();
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test('@core schedule trigger keeps its config across type switches and previews the next run', async ({ pageAs, fixtures }) => {
		const page = await pageAs('owner');
		await openWorkflows(page, fixtures.workspace.id);
		await page.getByRole('button', { name: 'New workflow' }).first().click();
		const dialog = page.getByRole('dialog');
		await waitForSettled(dialog.getByRole('heading', { name: 'New workflow' }));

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
		await expect(page.getByRole('dialog')).toHaveCount(0);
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
});
