import { authFile, expect, test, uniqueSuffix, waitForSettled } from './fixtures';
import type { Page } from '@playwright/test';

test.use({ storageState: authFile('owner') });

// The calendar page renders its header immediately; no notice to dismiss.
async function openCalendar(page: Page, workspaceId: string, userId: string) {
	await page.goto(`/app/${workspaceId}/calendar/${userId}`);
	await expect(page.getByRole('heading', { name: 'Calendar Events' })).toBeVisible();
}

async function switchView(page: Page, from: string, to: string) {
	await page.getByRole('button', { name: `View: ${from}`, exact: true }).click();
	await page.getByRole('option', { name: to, exact: true }).click();
	await expect(page.getByRole('button', { name: `View: ${to}`, exact: true })).toBeVisible();
}

// Opens the edit dialog for an event chip. Retried because the month grid can
// re-render under the click; once open, the panel is waited on so the clicks
// inside it cannot land on the still-animating backdrop.
async function openEvent(page: Page, name: string) {
	const heading = page.getByRole('dialog').getByRole('heading').first();
	await expect(async () => {
		await page.getByText(name, { exact: true }).click();
		await expect(heading).toBeVisible({ timeout: 3_000 });
	}).toPass({ timeout: 30_000 });
	await waitForSettled(heading);
}

test.describe('calendar views', () => {
	test('@core switches between week, month and day views', async ({ page, fixtures, apiAs }) => {
		// the seeded week can be empty, and an empty week/day shows the empty
		// state instead of the hour grid: pin an event to today first
		const owner = await apiAs('owner');
		const start = new Date();
		start.setHours(15, 0, 0, 0);
		const created = await owner.post(`/api/${fixtures.workspace.id}/calendar/create`, {
			data: {
				name: 'E2E views event',
				is_private: false,
				start_time: start.toISOString(),
				end_time: new Date(start.getTime() + 60 * 60 * 1000).toISOString(),
				recurrence_rule: '',
			},
		});
		const eventId = (await created.json()).data as string;

		try {
			await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);

			// the calendar defaults to the week view
			await expect(page.getByText('0:00', { exact: true })).toBeVisible();

			await switchView(page, 'Week', 'Month');
			await expect(page.getByText('0:00', { exact: true })).toHaveCount(0);

			await switchView(page, 'Month', 'Day');
			await expect(page.getByText('0:00', { exact: true })).toBeVisible();
			await expect(page.getByRole('heading', { name: /^\w+day, \d{2} \w+ \d{4}$/ })).toBeVisible();
		} finally {
			await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${eventId}`);
		}
	});

	test('@core shows an empty state for a month with nothing scheduled', async ({ page, fixtures }) => {
		await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
		await switchView(page, 'Week', 'Month');

		// the seeder spreads events over ±30 days, so two months ahead is empty
		// (two "Next" buttons exist: the header chevron and the mini calendar)
		const next = page.getByRole('button', { name: 'Next' }).first();
		await next.click();
		await next.click();

		await expect(page.getByRole('heading', { name: 'No events found' })).toBeVisible();
	});

	test('opens another user calendar and 404s on a malformed user id', async ({ page, fixtures }) => {
		await openCalendar(page, fixtures.workspace.id, fixtures.users.member.id);

		await page.goto(`/app/${fixtures.workspace.id}/calendar/not-a-user`);
		await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
	});
});

test.describe('calendar events', () => {
	// The event is created through the API because the modal's date/time
	// listboxes are unreliable in WebKit; the edit and delete flows, which are
	// the ones that mutate existing state, run through the UI.
	test('@core edits and deletes an event', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E Event ${suffix}`;
		const updated = `${name} updated`;
		const owner = await apiAs('owner');

		// 15:00 today: the seeder only places events at hours 0-7, so nothing overlaps
		const start = new Date();
		start.setHours(15, 0, 0, 0);
		const end = new Date(start.getTime() + 60 * 60 * 1000);
		const created = await owner.post(`/api/${fixtures.workspace.id}/calendar/create`, {
			data: {
				name,
				description: 'created by the calendar spec',
				is_private: false,
				start_time: start.toISOString(),
				end_time: end.toISOString(),
				recurrence_rule: '',
			},
		});
		expect(created.status()).toBe(200);
		const eventId = (await created.json()).data as string;

		try {
			await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
			await switchView(page, 'Week', 'Month');
			await expect(page.getByText(name, { exact: true })).toBeVisible();

			await openEvent(page, name);
			const editModal = page.getByRole('dialog');
			await expect(editModal.getByRole('heading', { name: `Update event: ${name}` })).toBeVisible();
			await editModal.getByLabel('Event Name').fill(updated);
			await editModal.getByRole('button', { name: 'Save', exact: true }).click();

			// the observable effect of the save: the chip is renamed in the grid
			await expect(page.getByText(updated, { exact: true })).toBeVisible();

			await openEvent(page, updated);
			const deleteModal = page.getByRole('dialog');
			await deleteModal.getByRole('button', { name: 'Delete', exact: true }).click();
			const confirmDialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Are you sure?' }) });
			await confirmDialog.getByRole('button', { name: 'Confirm' }).click();
			await expect(page.getByText(updated, { exact: true })).toHaveCount(0);
		} finally {
			// the UI delete is the normal path; this keeps a failed run from leaking the row
			await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${eventId}`);
		}
	});
});
