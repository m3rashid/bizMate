import type { FixturesData } from './fixtures';

// A row pairs one role with the UI it should see and the API that backs the
// same action. Both sides are asserted, so a control hidden in the UI while
// its endpoint stays open (or the reverse) fails the row.

export type UiExpectation = 'rendered' | 'unauthorized' | 'workspace-not-found';

export type ControlExpectation = {
	kind: 'heading' | 'button' | 'link';
	name: string;
	visible: boolean;
};

export type UiCase = {
	path: string;
	expect: UiExpectation;
	heading?: string;
	control?: ControlExpectation;
};

export type ApiCase = {
	method: 'GET' | 'POST';
	path: string;
	data?: unknown;
	expectStatus: number;
};

export type MatrixRow = {
	name: string;
	role: string;
	ui?: UiCase;
	api?: ApiCase;
};

const memberRoles = ['owner', 'admin', 'member', 'viewer'];

// Every workspace member can open these pages; the API behind each one must
// answer for the same role.
const pages: Array<{
	name: string;
	path: (fixtures: FixturesData, role: string) => string;
	heading: string;
	api: (fixtures: FixturesData) => string;
}> = [
	{
		name: 'workspace dashboard',
		path: (fixtures) => `/app/${fixtures.workspace.id}`,
		heading: 'Members',
		api: (fixtures) => `/api/${fixtures.workspace.id}/dashboard/workspace-home`,
	},
	{
		name: 'forms page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/forms?page=1`,
		heading: 'Forms',
		api: (fixtures) => `/api/${fixtures.workspace.id}/forms/all?page=1&limit=15`,
	},
	{
		name: 'calendar page',
		path: (fixtures, role) => `/app/${fixtures.workspace.id}/calendar/${fixtures.users[role].id}`,
		heading: 'Calendar Events',
		api: (fixtures) => `/api/${fixtures.workspace.id}/calendar/month`,
	},
	{
		name: 'hr users page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/hr?tab=users&page=1`,
		heading: 'Members',
		api: (fixtures) => `/api/auth/${fixtures.workspace.id}/users/all?page=1&limit=15`,
	},
	{
		name: 'hr roles page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/hr?tab=roles&page=1`,
		heading: 'Roles',
		api: (fixtures) => `/api/${fixtures.workspace.id}/permissions/roles/all`,
	},
	{
		name: 'admin activity page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/admin?tab=activity`,
		heading: 'Workspace Activity',
		api: (fixtures) => `/api/${fixtures.workspace.id}/activity/all?page=1&limit=15`,
	},
	{
		name: 'tasks page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/tasks`,
		heading: 'Tasks',
		api: (fixtures) => `/api/${fixtures.workspace.id}/tasks/all?page=1&limit=15`,
	},
	{
		name: 'projects page',
		path: (fixtures) => `/app/${fixtures.workspace.id}/projects?page=1`,
		heading: 'Projects',
		api: (fixtures) => `/api/${fixtures.workspace.id}/projects/all?page=1&limit=15`,
	},
];

export function buildMatrix(fixtures: FixturesData): MatrixRow[] {
	const rows: MatrixRow[] = [];
	const workspaceId = fixtures.workspace.id;

	for (const role of memberRoles) {
		for (const page of pages) {
			rows.push({
				name: `sees ${page.name}`,
				role,
				ui: { path: page.path(fixtures, role), expect: 'rendered', heading: page.heading },
				api: { method: 'GET', path: page.api(fixtures), expectStatus: 200 },
			});
		}
	}

	// Analytics checks its own object type (MD-76): every default role may read
	// the analysis of the seeded sample form.
	for (const role of memberRoles) {
		rows.push({
			name: 'can read form analytics',
			role,
			api: { method: 'GET', path: `/api/${workspaceId}/forms/analysis/${fixtures.sampleFormId}`, expectStatus: 200 },
		});
	}

	// The invite form and the add-role page are hidden from read-only roles.
	for (const role of ['owner', 'admin']) {
		rows.push({
			name: 'can open the invite form',
			role,
			ui: {
				path: `/app/${workspaceId}/hr?tab=invitations`,
				expect: 'rendered',
				control: { kind: 'heading', name: 'Invite a member to your workspace', visible: true },
			},
			api: { method: 'GET', path: `/api/auth/invites/all`, expectStatus: 200 },
		});
		rows.push({
			name: 'can open the add-role page',
			role,
			ui: { path: `/app/${workspaceId}/hr/add-role`, expect: 'rendered', heading: 'Add Role' },
			api: {
				method: 'POST',
				path: `/api/${workspaceId}/permissions/roles/create`,
				data: {
					name: 'E2E Matrix Role {{suffix}}',
					description: 'created by the access-control matrix',
					workspaceId: '{{workspaceId}}',
					permissions: [{ object_type: 'form', level: 2 }],
				},
				expectStatus: 200,
			},
		});
	}

	for (const role of ['member', 'viewer']) {
		rows.push({
			name: 'cannot open the invite form',
			role,
			ui: {
				path: `/app/${workspaceId}/hr?tab=invitations`,
				expect: 'rendered',
				control: { kind: 'heading', name: 'Invite a member to your workspace', visible: false },
			},
			api: {
				method: 'POST',
				path: `/api/auth/${workspaceId}/invites/send`,
				data: { email: 'e2e-matrix-{{suffix}}@bizmate.test' },
				expectStatus: 401,
			},
		});
		rows.push({
			name: 'cannot open the add-role page',
			role,
			ui: {
				path: `/app/${workspaceId}/hr/add-role`,
				expect: 'unauthorized',
				control: { kind: 'heading', name: 'Add Role', visible: false },
			},
			api: {
				method: 'POST',
				path: `/api/${workspaceId}/permissions/roles/create`,
				data: {
					name: 'E2E Matrix Role {{suffix}}',
					description: 'must never be created',
					workspaceId: '{{workspaceId}}',
					permissions: [{ object_type: 'form', level: 2 }],
				},
				expectStatus: 401,
			},
		});
	}

	// Read-only roles can open the pages but cannot write through their APIs.
	for (const role of ['member', 'viewer']) {
		rows.push({
			name: 'cannot create tasks',
			role,
			api: {
				method: 'POST',
				path: `/api/${workspaceId}/tasks/create`,
				data: { title: 'E2E Matrix task {{suffix}}' },
				expectStatus: 401,
			},
		});
		rows.push({
			name: 'cannot create projects',
			role,
			api: {
				method: 'POST',
				path: `/api/${workspaceId}/projects/create`,
				data: { name: 'E2E Matrix project {{suffix}}' },
				expectStatus: 401,
			},
		});
	}

	// The invitee exists but is not a workspace member yet. The Next
	// middleware only validates that the workspace ID exists, so the shell
	// loads while every workspace-scoped API refuses the session.
	rows.push({
		name: 'cannot see workspace data',
		role: 'invitee',
		ui: {
			path: `/app/${workspaceId}`,
			expect: 'rendered',
			control: { kind: 'heading', name: 'Members', visible: false },
		},
		api: { method: 'GET', path: `/api/${workspaceId}/dashboard/workspace-home`, expectStatus: 401 },
	});
	rows.push({
		name: 'cannot open workspace settings',
		role: 'invitee',
		ui: { path: `/app/${workspaceId}/hr?tab=users`, expect: 'unauthorized' },
		api: { method: 'GET', path: `/api/${workspaceId}/permissions/all`, expectStatus: 401 },
	});

	// An id that exists as a UUID but not as a workspace is rewritten by the
	// Next middleware to the workspace-not-found page.
	rows.push({
		name: 'unknown workspace ids render not-found',
		role: 'member',
		ui: { path: '/app/{{unknownWorkspaceId}}', expect: 'workspace-not-found' },
		api: { method: 'GET', path: '/api/{{unknownWorkspaceId}}/forms/all?page=1&limit=15', expectStatus: 401 },
	});

	return rows;
}

export function fillTemplate(template: string, fixtures: FixturesData, role: string, suffix: string): string {
	return template
		.replaceAll('{{workspaceId}}', fixtures.workspace.id)
		.replaceAll('{{unknownWorkspaceId}}', '00000000-0000-0000-0000-000000000001')
		.replaceAll('{{selfUserId}}', fixtures.users[role]?.id ?? '')
		.replaceAll('{{memberUserId}}', fixtures.users.member?.id ?? '')
		.replaceAll('{{sampleFormId}}', fixtures.sampleFormId)
		.replaceAll('{{suffix}}', suffix);
}

export function resolveTemplateValue(value: unknown, fixtures: FixturesData, role: string, suffix: string): unknown {
	if (typeof value === 'string') return fillTemplate(value, fixtures, role, suffix);
	if (Array.isArray(value)) return value.map((item) => resolveTemplateValue(item, fixtures, role, suffix));
	if (value && typeof value === 'object') {
		return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, resolveTemplateValue(item, fixtures, role, suffix)]));
	}
	return value;
}
