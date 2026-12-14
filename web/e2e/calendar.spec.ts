import { authFile, expect, test, uniqueSuffix, waitForSettled } from './fixtures';
import type { Page } from '@playwright/test';

test.use({ storageState: authFile('owner') });

// The calendar page renders its header immediately; no notice to dismiss.
async function openCalendar(page: Page, workspaceId: string, userId: string) {
	await page.goto(`/app/${workspaceId}/calendar/${userId}`);
	await expect(page.getByRole('heading', { name: 'Calendar Events' })).toBeVisible();
}

async function switchView(page: Page, from: string, to: string) {
	// the click can land before hydration and do nothing: retry until the
	// option is actually rendered
	await expect(async () => {
		await page.getByRole('button', { name: `View: ${from}`, exact: true }).click();
		await expect(page.getByRole('option', { name: to, exact: true })).toBeVisible({ timeout: 2_000 });
	}).toPass({ timeout: 30_000 });
	await page.getByRole('option', { name: to, exact: true }).click();
	await expect(page.getByRole('button', { name: `View: ${to}`, exact: true })).toBeVisible();
}

// Opens the edit dialog for an event chip. Retried because the month grid can
// re-render under the click; once open, the panel is waited on so the clicks
// inside it cannot land on the still-animating backdrop.
async function openEvent(page: Page, name: string) {
	const heading = page.getByRole('dialog').getByRole('heading').first();
	await expect(async () => {
		// a recurring event renders one chip per occurrence in the month grid
		await page.getByText(name, { exact: true }).first().click();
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

test.describe('calendar interop and team calendars', () => {
	test('@core the calendar switcher opens a teammate read-only calendar', async ({ page, fixtures }) => {
		await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
		await page.getByRole('button', { name: `Calendar: ${fixtures.users.owner.name}` }).click();
		await page.getByRole('option', { name: fixtures.users.member.name, exact: true }).click();

		await expect(page).toHaveURL(new RegExp(`/calendar/${fixtures.users.member.id}`));
		await expect(page.getByRole('heading', { name: 'Calendar Events' })).toBeVisible();
		// a teammate calendar is read-only: no creation control
		await expect(page.getByRole('button', { name: 'New event' })).toHaveCount(0);

		// the HR user card is the other entry point
		await expect(async () => {
			await page.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=1`);
			await page
				.getByRole('button', { name: `View ${fixtures.users.member.name} calendar` })
				.first()
				.click();
			await expect(page).toHaveURL(new RegExp(`/calendar/${fixtures.users.member.id}`), { timeout: 5_000 });
		}).toPass({ timeout: 30_000 });
	});

	test('@core agenda view lists an event with its time and location', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E agenda ${suffix}`;
		const owner = await apiAs('owner');
		const start = new Date();
		start.setHours(15, 0, 0, 0);
		const created = await owner.post(`/api/${fixtures.workspace.id}/calendar/create`, {
			data: {
				name,
				description: '',
				location: `Room ${suffix}`,
				is_private: false,
				start_time: start.toISOString(),
				end_time: new Date(start.getTime() + 60 * 60 * 1000).toISOString(),
				recurrence_rule: '',
			},
		});
		const eventId = (await created.json()).data as string;

		try {
			await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
			await switchView(page, 'Week', 'Agenda');
			await expect(page.getByText(name, { exact: true })).toBeVisible();
			await expect(page.getByText(`Room ${suffix}`, { exact: true })).toBeVisible();
		} finally {
			await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${eventId}`);
		}
	});

	test('@core subscribes, exports and imports through the interop modal', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E imported ${suffix}`;
		const owner = await apiAs('owner');
		await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
		await page.getByRole('button', { name: 'Import / export' }).click();
		const dialog = page.getByRole('dialog');
		await expect(dialog.getByRole('heading', { name: 'Import, export and subscribe' })).toBeVisible();

		// the subscription link is fetched when the modal opens
		await expect(dialog.getByLabel('Calendar feed')).not.toHaveValue('');
		await expect(dialog.getByRole('link', { name: 'Export calendar (.ics)' })).toHaveAttribute('href', /\/calendar\/ics$/);

		// clean up the imported event so reruns stay deterministic
		let imported: { id: string; name: string } | undefined;
		try {
			const ics = [
				'BEGIN:VCALENDAR',
				'VERSION:2.0',
				'BEGIN:VEVENT',
				`UID:${suffix}@bizmate.test`,
				'DTSTART:20261220T100000Z',
				'DTEND:20261220T110000Z',
				`SUMMARY:${name}`,
				'END:VEVENT',
				'END:VCALENDAR',
			].join('\r\n');
			await dialog.getByLabel('Choose a .ics file').setInputFiles({ name: 'events.ics', mimeType: 'text/calendar', buffer: Buffer.from(ics) });
			await expect(page.getByText('Calendar events imported successfully')).toBeVisible();
			await expect(dialog).toHaveCount(0);

			const month = await (await owner.get(`/api/${fixtures.workspace.id}/calendar/month?view=month&year=2026&month=12`)).json();
			imported = (month.data as Array<{ id: string; name: string }>).find((event) => event.name === name);
			expect(imported, 'imported event should be visible through the API').toBeTruthy();
		} finally {
			if (imported) await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${imported.id}`);
		}
	});

	test('@core edits a recurring series: scope, repeat and reminder', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E recurring ${suffix}`;
		const owner = await apiAs('owner');
		const start = new Date();
		start.setHours(17, 0, 0, 0);
		const created = await owner.post(`/api/${fixtures.workspace.id}/calendar/create`, {
			data: {
				name,
				is_private: false,
				start_time: start.toISOString(),
				end_time: new Date(start.getTime() + 60 * 60 * 1000).toISOString(),
				recurrence_rule: 'FREQ=WEEKLY;INTERVAL=1',
			},
		});
		expect(created.status()).toBe(200);
		const eventId = (await created.json()).data as string;

		try {
			await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
			await switchView(page, 'Week', 'Month');
			await openEvent(page, name);
			const modal = page.getByRole('dialog');
			await expect(modal.getByRole('heading', { name: `Update event: ${name}` })).toBeVisible();
			await expect(modal.getByRole('button', { name: /^Repeat:/ })).toContainText('Weekly');
			await expect(modal.getByRole('button', { name: /^Apply changes to:/ })).toBeVisible();

			await modal.getByRole('button', { name: /^Repeat:/ }).click();
			await page.getByRole('option', { name: 'Daily', exact: true }).click();
			await modal.getByRole('button', { name: /^Apply changes to:/ }).click();
			await page.getByRole('option', { name: 'All events', exact: true }).click();
			await modal.getByRole('button', { name: /^Reminder:/ }).click();
			await page.getByRole('option', { name: '1 hour before', exact: true }).click();
			await modal.getByRole('button', { name: 'Save', exact: true }).click();

			await expect
				.poll(
					async () => {
						const single = await (await owner.get(`/api/${fixtures.workspace.id}/calendar/single/${eventId}`)).json();
						return { rule: single.data?.recurrence_rule as string, reminder: single.data?.reminder_minutes as number };
					},
					{ timeout: 15_000 }
				)
				.toEqual({ rule: expect.stringContaining('FREQ=DAILY'), reminder: 60 });
		} finally {
			await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${eventId}`);
		}
	});
});

test.describe('calendar scheduling', () => {
	test('@core find a time suggests slots for the chosen attendees', async ({ page, fixtures }) => {
		await openCalendar(page, fixtures.workspace.id, fixtures.users.owner.id);
		// the empty state renders its own "New event" button; both open the same modal
		await page.getByRole('button', { name: 'New event' }).first().click();
		const modal = page.getByRole('dialog');
		await expect(modal.getByRole('heading', { name: 'New event' })).toBeVisible();
		await modal.getByLabel('Event Name').fill('E2E find a time');

		// the panel only exists once the event has an attendee
		await modal.getByRole('button', { name: 'Attendees', exact: true }).click();
		await page.getByRole('option', { name: fixtures.users.member.name, exact: true }).click();
		await page.keyboard.press('Escape');
		await expect(modal.getByText('Find a time')).toBeVisible();

		await modal.getByRole('button', { name: 'Suggest times' }).click();
		// slots render as "Fri 11 Dec, 9:00 AM" pills; the seeded events leave free hours
		await expect(modal.getByRole('button', { name: /^\w{3} \d{1,2} \w{3}, \d{1,2}:\d{2} [AP]M$/ }).first()).toBeVisible();
	});

	test('@core an invitee accepts a calendar invite', async ({ fixtures, apiAs, pageAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E invite ${suffix}`;
		const owner = await apiAs('owner');
		const start = new Date();
		start.setHours(15, 0, 0, 0);
		const created = await owner.post(`/api/${fixtures.workspace.id}/calendar/create`, {
			data: {
				name,
				is_private: false,
				start_time: start.toISOString(),
				end_time: new Date(start.getTime() + 60 * 60 * 1000).toISOString(),
				recurrence_rule: '',
				attendee_ids: [fixtures.users.member.id],
			},
		});
		expect(created.status()).toBe(200);
		const eventId = (await created.json()).data as string;

		try {
			const member = await pageAs('member');
			await openCalendar(member, fixtures.workspace.id, fixtures.users.member.id);
			await switchView(member, 'Week', 'Month');
			await openEvent(member, name);
			const modal = member.getByRole('dialog');
			await expect(modal.getByText('You are invited to this event.')).toBeVisible();
			await modal.getByRole('button', { name: 'Accept' }).click();

			await expect
				.poll(async () => {
					const single = await (await owner.get(`/api/${fixtures.workspace.id}/calendar/single/${eventId}`)).json();
					const participants = single.data?.participants as Array<{ user_id: string; invite_status: number }>;
					return participants.find((participant) => participant.user_id === fixtures.users.member.id)?.invite_status;
				})
				.toBe(1);
		} finally {
			await owner.post(`/api/${fixtures.workspace.id}/calendar/delete/${eventId}`);
		}
	});
});
