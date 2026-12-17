import { authFile, expect, test } from './fixtures';

// The command bar is useful without an agent (it ships first), so this spec covers navigation and the empty panel state without an LLM provider; provider-backed streaming belongs to the agent e2e follow-up.
test.describe('agents', () => {
	test.use({ storageState: authFile('owner') });

	test('@core command bar navigates and opens the agent panel', async ({ page, fixtures }) => {
		const workspaceId = fixtures.workspace.id;
		await page.goto(`/app/${workspaceId}`);

		const trigger = page.getByRole('button', { name: 'Search or ask' });
		await expect(trigger).toBeVisible();
		await trigger.click();

		const input = page.getByPlaceholder('Search or ask');
		await expect(input).toBeVisible();
		await input.fill('tasks');
		// the ask entry sorts first, so move to the first navigation result
		await page.keyboard.press('ArrowDown');
		await page.keyboard.press('Enter');
		await expect(page).toHaveURL(new RegExp(`/app/${workspaceId}/tasks`));

		// a question opens the panel; with no agent configured it explains that
		await page.getByRole('button', { name: 'Search or ask' }).click();
		await page.getByPlaceholder('Search or ask').fill('summarize my week');
		await page.keyboard.press('Enter');

		// the panel is the aside: getByLabel('Agent') also matches the "Ask the agent" and "Agent settings" buttons
		const panel = page.getByRole('complementary', { name: 'Agent' });
		await expect(panel).toBeVisible();
		// another spec may already have created an agent for this user: both the explanatory state and the composer are valid panel content
		await expect(panel.getByText('No agent yet').or(panel.getByPlaceholder('Ask a question or describe a task')).first()).toBeVisible();
	});
});
