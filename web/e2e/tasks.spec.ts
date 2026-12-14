import { authFile, expect, test, uniqueSuffix, waitForSettled } from './fixtures';
import type { APIRequestContext, Page } from '@playwright/test';

async function findTaskId(api: APIRequestContext, workspaceId: string, title: string) {
	const body = await (await api.get(`/api/${workspaceId}/tasks/all?limit=100&search=${encodeURIComponent(title)}`)).json();
	return (body.data.docs as Array<{ id: string; title: string }>).find((doc) => doc.title === title)?.id;
}

async function deleteTask(api: APIRequestContext, workspaceId: string, id?: string) {
	if (id) await api.post(`/api/${workspaceId}/tasks/delete/${id}`);
}

function localDateTimeInput(date: Date) {
	const pad = (value: number) => String(value).padStart(2, '0');
	return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

async function openTaskDrawer(page: Page, workspaceId: string, taskId: string, title: string) {
	await page.goto(`/app/${workspaceId}/tasks?task=${taskId}`);
	const drawer = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: title }) });
	// the dialog root itself has no box (its children are fixed): assert its title
	await expect(drawer.getByRole('heading', { name: title })).toBeVisible();
	return drawer;
}

test.describe('tasks', () => {
	test.use({ storageState: authFile('owner') });

	test('@core creates a task with every field and enriches it from the detail drawer', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const title = `E2E task ${suffix}`;
		const projectName = `E2E task project ${suffix}`;
		const labelName = `E2E task label ${suffix}`;
		const subtaskTitle = `E2E subtask ${suffix}`;
		const owner = await apiAs('owner');
		const project = await owner.post(`/api/${workspaceId}/projects/create`, { data: { name: projectName } });
		const projectId = (await project.json()).data.id as string;
		const label = await owner.post(`/api/${workspaceId}/tasks/labels/create`, { data: { name: labelName } });
		const labelId = (await label.json()).data.id as string;
		let taskId: string | undefined;

		try {
			await page.goto(`/app/${workspaceId}/tasks`);
			await page.getByRole('button', { name: 'New task' }).first().click();
			const dialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'New task' }) });
			await waitForSettled(dialog.getByRole('heading', { name: 'New task' }));

			await dialog.getByLabel(/^Title/).fill(title);
			await dialog.getByLabel('Description').fill('created by the tasks spec');
			await dialog.getByRole('button', { name: 'Status: To do' }).click();
			await page.getByRole('option', { name: 'In progress', exact: true }).click();
			await dialog.getByRole('button', { name: 'Priority: No priority' }).click();
			await page.getByRole('option', { name: 'High', exact: true }).click();
			const due = new Date();
			due.setDate(due.getDate() + 3);
			due.setHours(10, 30, 0, 0);
			await dialog.getByLabel('Due date').fill(localDateTimeInput(due));
			await dialog.getByRole('button', { name: 'Project: No project' }).click();
			await page.getByRole('option', { name: projectName, exact: true }).click();

			// multi-selects stay open after a pick, so close them explicitly
			await dialog.getByRole('button', { name: 'Assignees' }).click();
			await page.getByRole('option', { name: fixtures.users.owner.name, exact: true }).click();
			await page.keyboard.press('Escape');
			await dialog.getByRole('button', { name: 'Labels' }).click();
			await page.getByRole('option', { name: labelName, exact: true }).click();
			await page.keyboard.press('Escape');

			await dialog.getByRole('button', { name: 'Create', exact: true }).click();
			await expect(page.getByRole('heading', { name: title })).toBeVisible();

			taskId = await findTaskId(owner, workspaceId, title);
			expect(taskId, 'created task should be listed').toBeTruthy();

			// the drawer shows the stored fields
			const drawer = await openTaskDrawer(page, workspaceId, taskId!, title);
			await expect(drawer.getByText('In progress', { exact: true }).first()).toBeVisible();
			await expect(drawer.getByText('High', { exact: true }).first()).toBeVisible();
			await expect(drawer.getByText(projectName, { exact: true }).first()).toBeVisible();
			await expect(drawer.getByText(labelName, { exact: true }).first()).toBeVisible();
			await expect(drawer.getByText(fixtures.users.owner.name, { exact: true }).first()).toBeVisible();

			// checklist, comment, subtask and attachment from the drawer
			await drawer.getByPlaceholder('Add checklist item').fill('first item');
			await drawer.getByRole('button', { name: 'Add', exact: true }).click();
			await expect(drawer.getByText('first item')).toBeVisible();
			// the checkbox is controlled by the server response: click, then wait for it to flip
			await drawer.getByRole('checkbox', { name: 'first item' }).click();
			await expect(drawer.getByRole('checkbox', { name: 'first item' })).toBeChecked();

			await drawer.getByPlaceholder('Write a comment').fill('a comment from e2e');
			await drawer.getByRole('button', { name: 'Add comment' }).click();
			await expect(drawer.getByText('a comment from e2e')).toBeVisible();

			await drawer.getByRole('button', { name: 'Add subtask' }).click();
			const subtaskDialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'New task' }) });
			await waitForSettled(subtaskDialog.getByRole('heading', { name: 'New task' }));
			await subtaskDialog.getByLabel(/^Title/).fill(subtaskTitle);
			await subtaskDialog.getByRole('button', { name: 'Create', exact: true }).click();
			await expect(drawer.getByRole('button', { name: new RegExp(subtaskTitle) })).toBeVisible();

			await drawer.locator('input[type="file"]').setInputFiles({
				name: 'notes.txt',
				mimeType: 'text/plain',
				buffer: Buffer.from('hello from the tasks spec'),
			});
			await expect(drawer.getByRole('button', { name: 'notes.txt', exact: true })).toBeVisible();

			// and the API holds all of it
			const detail = await (await owner.get(`/api/${workspaceId}/tasks/one/${taskId}`)).json();
			const task = detail.data;
			expect(task.title).toBe(title);
			expect(task.status).toBe('in_progress');
			expect(task.priority).toBe(3);
			expect(task.project_id).toBe(projectId);
			expect(task.checklist).toHaveLength(1);
			expect(task.checklist[0].done).toBe(true);
			expect(task.comments).toHaveLength(1);
			expect(task.subtasks).toHaveLength(1);
			expect(task.attachments).toHaveLength(1);
		} finally {
			if (taskId) {
				const detail = await (await owner.get(`/api/${workspaceId}/tasks/one/${taskId}`)).json();
				for (const subtask of (detail.data?.subtasks ?? []) as Array<{ id: string }>) await deleteTask(owner, workspaceId, subtask.id);
				await deleteTask(owner, workspaceId, taskId);
			}
			await owner.post(`/api/${workspaceId}/tasks/labels/delete`, { data: { id: labelId } });
			await owner.post(`/api/${workspaceId}/projects/delete/${projectId}`);
		}
	});

	test('@core searches, filters, saves a view and bulk-deletes tasks', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const owner = await apiAs('owner');
		const alpha = `E2E alpha ${suffix}`;
		const beta = `E2E beta ${suffix}`;
		const viewName = `E2E view ${suffix}`;
		const ids: string[] = [];

		try {
			for (const [title, status] of [
				[alpha, 'todo'],
				[beta, 'done'],
			]) {
				const created = await owner.post(`/api/${workspaceId}/tasks/create`, { data: { title, status } });
				expect(created.status()).toBe(201);
				ids.push((await created.json()).data.id);
			}

			await page.goto(`/app/${workspaceId}/tasks`);
			// the fill can land before hydration and be reset: retry until it filters
			await expect(async () => {
				await page.getByPlaceholder('Search tasks').fill(alpha);
				await expect(page.getByRole('heading', { name: beta })).toHaveCount(0, { timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
			await expect(page.getByRole('heading', { name: alpha })).toBeVisible();
			await page.getByPlaceholder('Search tasks').fill('');

			// filters live behind the Filters pill now
			await page.getByRole('button', { name: 'Filters' }).click();
			await page.getByRole('button', { name: 'Status: All' }).click();
			await page.getByRole('option', { name: 'Done', exact: true }).click();
			await expect(page.getByRole('heading', { name: beta })).toBeVisible();
			await expect(page.getByRole('heading', { name: alpha })).toHaveCount(0);

			// save the active filter and re-apply it after resetting
			await page.getByRole('button', { name: 'Save view' }).click();
			const modal = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Save view' }) });
			await modal.getByLabel('View name').fill(viewName);
			await modal.getByRole('button', { name: 'Save', exact: true }).click();
			await expect(page.getByRole('button', { name: viewName, exact: true })).toBeVisible();

			await page.getByRole('button', { name: 'Status: Done' }).click();
			await page.getByRole('option', { name: 'All', exact: true }).click();
			await expect(page.getByRole('heading', { name: alpha })).toBeVisible();
			await page.getByRole('button', { name: viewName, exact: true }).click();
			await expect(page.getByRole('button', { name: 'Status: Done' })).toBeVisible();
			await expect(page.getByRole('heading', { name: beta })).toBeVisible();

			// reset, then bulk delete both through the selection bar
			await page.getByRole('button', { name: 'Status: Done' }).click();
			await page.getByRole('option', { name: 'All', exact: true }).click();
			await page.getByRole('checkbox', { name: alpha }).check();
			await page.getByRole('checkbox', { name: beta }).check();
			await expect(page.getByText('2 selected')).toBeVisible();
			await page.getByRole('button', { name: 'Delete', exact: true }).click();
			await page
				.getByRole('dialog')
				.filter({ hasText: 'Are you sure you want to delete the selected tasks?' })
				.getByRole('button', { name: 'Confirm' })
				.click();
			await expect(page.getByRole('heading', { name: alpha })).toHaveCount(0);
			await expect(page.getByRole('heading', { name: beta })).toHaveCount(0);
		} finally {
			for (const id of ids) await deleteTask(owner, workspaceId, id);
			// saved views are per-user and persist: remove the one this test made
			const views = await (await owner.get(`/api/${workspaceId}/tasks/views/all`)).json();
			const view = ((views.data ?? []) as Array<{ id: string; name: string }>).find((entry) => entry.name === viewName);
			if (view) await owner.post(`/api/${workspaceId}/tasks/views/delete`, { data: { id: view.id } });
		}
	});

	test('@core the board shows tasks in their columns and moves one by drag', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const owner = await apiAs('owner');
		const title = `E2E board ${suffix}`;
		let id: string | undefined;

		try {
			const created = await owner.post(`/api/${workspaceId}/tasks/create`, { data: { title, status: 'todo' } });
			id = (await created.json()).data.id;
			await page.goto(`/app/${workspaceId}/tasks`);
			await page.getByRole('button', { name: 'Board', exact: true }).click();

			// columns are chip + count, not headings
			for (const [column, status] of [
				['To do', 'todo'],
				['In progress', 'in_progress'],
				['Done', 'done'],
				['Canceled', 'canceled'],
			] as const) {
				await expect(page.getByTestId(`board-column-${status}`).getByText(column, { exact: true }).first()).toBeVisible();
			}
			const card = page.locator('[aria-roledescription="draggable"]').filter({ hasText: title });
			await expect(card).toBeVisible();

			// dnd-kit uses a pointer sensor: a real mouse drag with an activation move
			const doneColumn = page.getByTestId('board-column-done');
			await expect(async () => {
				const before = await (await owner.get(`/api/${workspaceId}/tasks/one/${id}`)).json();
				if (before.data.status === 'done') return;
				// the card can sit below the fold in a long column: a drag outside
				// the viewport hits nothing
				await card.scrollIntoViewIfNeeded();
				const cardBox = (await card.boundingBox())!;
				const columnBox = (await doneColumn.boundingBox())!;
				await page.mouse.move(cardBox.x + 20, cardBox.y + 20);
				await page.mouse.down();
				await page.mouse.move(cardBox.x + 40, cardBox.y + 40, { steps: 5 });
				await page.mouse.move(columnBox.x + columnBox.width / 2, columnBox.y + 80, { steps: 10 });
				await page.mouse.up();
				await expect
					.poll(async () => (await (await owner.get(`/api/${workspaceId}/tasks/one/${id}`)).json()).data.status, { timeout: 5_000 })
					.toBe('done');
			}).toPass({ timeout: 60_000 });
		} finally {
			await deleteTask(owner, workspaceId, id);
		}
	});

	test('@core moves a task with the keyboard on the board', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const owner = await apiAs('owner');
		const title = `E2E keyboard ${suffix}`;
		let id: string | undefined;

		try {
			const created = await owner.post(`/api/${workspaceId}/tasks/create`, { data: { title, status: 'todo' } });
			id = (await created.json()).data.id;
			await page.goto(`/app/${workspaceId}/tasks`);
			await page.getByRole('button', { name: 'Board', exact: true }).click();

			const card = page.locator('[aria-roledescription="draggable"]').filter({ hasText: title });
			await expect(card).toBeVisible();
			const doneColumn = page.getByTestId('board-column-done');

			// dnd-kit keyboard sensor: Space picks up, arrows move, Space drops
			await card.focus();
			await page.keyboard.press('Space');
			await expect(card).toHaveClass(/opacity-40/);

			// walk towards the Done column's center on the 25px arrow grid; the
			// column rings while it is the drop target, so stop as soon as it does
			const cardBox = (await card.boundingBox())!;
			const doneBox = (await doneColumn.boundingBox())!;
			const dx = doneBox.x + doneBox.width / 2 - (cardBox.x + cardBox.width / 2);
			const dy = doneBox.y + doneBox.height / 2 - (cardBox.y + cardBox.height / 2);
			const isOverDone = () => doneColumn.evaluate((element) => element.className.includes('border-primary'));
			const pressUntilDone = async (key: string, times: number) => {
				for (let step = 0; step < times; step++) {
					if (await isOverDone()) return true;
					await page.keyboard.press(key);
				}
				return isOverDone();
			};
			// vertical first: in the 2-column layout Done is the row below
			const vertical = dy >= 0 ? 'ArrowDown' : 'ArrowUp';
			const horizontal = dx >= 0 ? 'ArrowRight' : 'ArrowLeft';
			const reached =
				(await pressUntilDone(vertical, Math.ceil(Math.abs(dy) / 25) + 2)) || (await pressUntilDone(horizontal, Math.ceil(Math.abs(dx) / 25) + 2));
			expect(reached, 'the keyboard drag should reach the Done column').toBe(true);
			await page.keyboard.press('Space');

			await expect
				.poll(async () => (await (await owner.get(`/api/${workspaceId}/tasks/one/${id}`)).json()).data.status, { timeout: 15_000 })
				.toBe('done');
		} finally {
			await deleteTask(owner, workspaceId, id);
		}
	});

	test('@core a project tracks its tasks and keeps them when deleted', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const owner = await apiAs('owner');
		const projectName = `E2E project ${suffix}`;
		const taskTitle = `E2E project task ${suffix}`;
		let projectId: string | undefined;
		let taskId: string | undefined;

		try {
			await page.goto(`/app/${workspaceId}/projects`);
			await page.getByRole('button', { name: 'New project' }).click();
			const dialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'New project' }) });
			await waitForSettled(dialog.getByRole('heading', { name: 'New project' }));
			await dialog.getByLabel(/^Name/).fill(projectName);
			await dialog.getByRole('button', { name: 'Status: Active' }).click();
			await page.getByRole('option', { name: 'Paused', exact: true }).click();
			await dialog.getByLabel('Target date').fill('2027-01-15T10:00');
			await dialog.getByRole('button', { name: 'Create', exact: true }).click();
			await expect(page.getByText(projectName, { exact: true })).toBeVisible();

			const list = await (await owner.get(`/api/${workspaceId}/projects/all?limit=100&search=${encodeURIComponent(projectName)}`)).json();
			projectId = (list.data.docs as Array<{ id: string }>)[0].id;

			await page.getByRole('link', { name: projectName }).click();
			await expect(page.getByRole('heading', { name: projectName })).toBeVisible();
			await expect(page.getByText('0/0 · 0%')).toBeVisible();

			await page.getByRole('button', { name: 'New task' }).first().click();
			const taskDialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'New task' }) });
			await waitForSettled(taskDialog.getByRole('heading', { name: 'New task' }));
			await taskDialog.getByLabel(/^Title/).fill(taskTitle);
			// opened from the project page, the project is preselected
			await expect(taskDialog.getByRole('button', { name: `Project: ${projectName}` })).toBeVisible();
			await taskDialog.getByRole('button', { name: 'Create', exact: true }).click();
			await expect(page.getByRole('heading', { name: taskTitle })).toBeVisible();
			await expect(page.getByText('0/1 · 0%')).toBeVisible();

			taskId = await findTaskId(owner, workspaceId, taskTitle);
			await owner.post(`/api/${workspaceId}/tasks/${taskId}/status`, { data: { status: 'done' } });
			await page.reload();
			await expect(page.getByText('1/1 · 100%')).toBeVisible();

			// deleting the project unassigns its tasks instead of deleting them.
			// The delete action lives on the list card, not the detail page.
			await page.goto(`/app/${workspaceId}/projects`);
			const card = page.locator('div.relative.h-min', { hasText: projectName }).first();
			await card.getByRole('button', { name: 'Delete project' }).click();
			await page.getByRole('dialog').filter({ hasText: 'Tasks in it are kept without a project.' }).getByRole('button', { name: 'Confirm' }).click();
			await expect(page.getByText(projectName, { exact: true })).toHaveCount(0);
			const tasks = await (await owner.get(`/api/${workspaceId}/tasks/all?limit=100&search=${encodeURIComponent(taskTitle)}`)).json();
			const kept = (tasks.data.docs as Array<{ id: string; project_id: string | null }>).find((task) => task.id === taskId);
			expect(kept, 'the task must survive the project delete').toBeTruthy();
			expect(kept!.project_id).toBeNull();
			projectId = undefined;
		} finally {
			if (projectId) await owner.post(`/api/${workspaceId}/projects/delete/${projectId}`);
			await deleteTask(owner, workspaceId, taskId);
		}
	});

	test('@core notifies assignees about assignment and comments', async ({ fixtures, pageAs, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const title = `E2E notify ${suffix}`;
		const owner = await apiAs('owner');
		let taskId: string | undefined;

		try {
			const created = await owner.post(`/api/${workspaceId}/tasks/create`, {
				data: { title, assignees: [fixtures.users.member.id] },
			});
			taskId = (await created.json()).data.id;
			await owner.post(`/api/${workspaceId}/tasks/${taskId}/comments`, { data: { body: 'please look at this' } });

			const member = await pageAs('member');
			await member.goto(`/app/${workspaceId}/notifications`);
			await expect(member.getByText(`You were assigned to ${title}`)).toBeVisible();
			await expect(member.getByText(`New comment on ${title}`)).toBeVisible();

			// category filter narrows the inbox
			await member.getByRole('button', { name: 'Task assigned' }).click();
			await expect(member.getByText(`You were assigned to ${title}`)).toBeVisible();
			await expect(member.getByText(`New comment on ${title}`)).toHaveCount(0);
		} finally {
			await deleteTask(owner, workspaceId, taskId);
		}
	});

	test('@core a task due date reaches the dashboard and the calendar', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const title = `E2E integration ${suffix}`;
		const owner = await apiAs('owner');
		const due = new Date();
		due.setHours(15, 0, 0, 0);
		const created = await owner.post(`/api/${workspaceId}/tasks/create`, {
			data: { title, due_date: due.toISOString(), assignees: [fixtures.users.owner.id] },
		});
		const taskId = (await created.json()).data.id as string;

		try {
			await page.goto(`/app/${workspaceId}`);
			await expect(page.getByRole('heading', { name: 'My tasks' })).toBeVisible();
			await expect(page.getByRole('link', { name: title })).toBeVisible();

			// the day view renders tasks due that day next to the events
			await page.goto(`/app/${workspaceId}/calendar/${fixtures.users.owner.id}`);
			await page.getByRole('button', { name: 'View: Week', exact: true }).click();
			await page.getByRole('option', { name: 'Day', exact: true }).click();
			await expect(page.getByRole('link', { name: title })).toBeVisible();
		} finally {
			await deleteTask(owner, workspaceId, taskId);
		}
	});

	test('@core creates a task from a form response and round-trips tasks CSV', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const importedTitle = `E2E imported ${suffix}`;
		const owner = await apiAs('owner');
		const createdIds: string[] = [];

		try {
			await page.goto(`/app/${workspaceId}/forms/${fixtures.sampleFormId}/responses`);
			await page.getByRole('button', { name: 'View' }).first().click();
			const detail = page.getByRole('dialog');
			await expect(detail.getByRole('heading', { name: 'Response details' })).toBeVisible();
			// the create response carries the new id: exact cleanup, no guessing
			const createResponse = page.waitForResponse(
				(response) => response.request().method() === 'POST' && response.url().includes(`/api/${workspaceId}/tasks/create`)
			);
			await detail.getByRole('button', { name: 'Create task' }).click();
			await expect(page.getByText('Task created from response')).toBeVisible();
			createdIds.push((await (await createResponse).json()).data.id as string);

			// export downloads the CSV
			await page.goto(`/app/${workspaceId}/tasks`);
			const downloadPromise = page.waitForEvent('download');
			await page.getByRole('button', { name: 'Export', exact: true }).click();
			const download = await downloadPromise;
			expect(download.suggestedFilename()).toBe('tasks.csv');

			// import creates the row from a CSV file
			await page.getByRole('button', { name: 'Import', exact: true }).click();
			const importDialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Import tasks' }) });
			await waitForSettled(importDialog.getByRole('heading', { name: 'Import tasks' }));
			await importDialog.getByLabel('Choose a CSV file').setInputFiles({
				name: 'tasks.csv',
				mimeType: 'text/csv',
				buffer: Buffer.from(`title,description\n${importedTitle},imported by e2e`),
			});
			await importDialog.getByRole('button', { name: 'Import', exact: true }).click();
			await expect.poll(() => findTaskId(owner, workspaceId, importedTitle), { timeout: 60_000 }).toBeTruthy();
			createdIds.push((await findTaskId(owner, workspaceId, importedTitle))!);
		} finally {
			for (const id of createdIds) await deleteTask(owner, workspaceId, id);
			// if the import response was lost mid-test, the unique title still finds it
			for (let id = await findTaskId(owner, workspaceId, importedTitle); id; id = await findTaskId(owner, workspaceId, importedTitle)) {
				await deleteTask(owner, workspaceId, id);
			}
		}
	});
});
