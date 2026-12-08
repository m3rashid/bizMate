import { expect, test, uniqueSuffix } from './fixtures';

// Two writers run in parallel (fullyParallel), each with its own suffix: if
// the suffix were not unique they would see each other's rows.
for (const writer of ['first', 'second']) {
	test(`parallel ${writer} writer only sees its own role`, async ({ fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E Isolation Role ${suffix}`;
		const workspaceId = fixtures.workspace.id;
		const owner = await apiAs('owner');
		let roleId: string | undefined;

		try {
			const created = await owner.post(`/api/${workspaceId}/permissions/roles/create`, {
				data: {
					name,
					description: 'created by the worker-isolation spec',
					workspaceId,
					permissions: [{ object_type: 'form', level: 2 }],
				},
			});
			expect(created.status()).toBe(200);

			const list = await owner.get(`/api/${workspaceId}/permissions/roles/all?page=1&limit=50`);
			expect(list.status()).toBe(200);
			const matching = ((await list.json()).data.docs as Array<{ id: string; name: string }>).filter((role) => role.name === name);
			expect(matching, `expected exactly one role named ${name}`).toHaveLength(1);
			roleId = matching[0].id;
		} finally {
			if (roleId) {
				await owner.post(`/api/${workspaceId}/permissions/roles/delete`, { data: { roleId } });
			}
		}
	});
}
