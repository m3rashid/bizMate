export const workspaceKey = '__wid__';

export const supportEmail = 'm3rashid.hussain@gmail.com';

export const exportableTables = ['form_response_table', 'user_table', 'forms_table', 'dashboard_table', 'contacts_table'] as const;

export const permissionObjectTypes = [
	'user',
	'workspace',
	'workspace_invite',
	'form',
	'form_responses',
	'form_analysis',
	'permission',
	'role',
	'activity',
	'calendar_event',
	'task',
	'project',
	'workflow',
	'agent',
] as const;

export const PERMISSION_NONE = 1;
export const PERMISSION_READ = 2;
export const PERMISSION_CREATE = 4;
export const PERMISSION_UPDATE = 8;
export const PERMISSION_DELETE = 16;
export const PERMISSION_EXPORT = 32;
export const PERMISSION_ADMIN = 64;

export const permissionLevelNumbers = [
	PERMISSION_NONE,
	PERMISSION_READ,
	PERMISSION_CREATE,
	PERMISSION_UPDATE,
	PERMISSION_DELETE,
	PERMISSION_EXPORT,
	PERMISSION_ADMIN,
] as const;

export const permissionLevelNumberToStringMap = {
	[PERMISSION_NONE]: 'none',
	[PERMISSION_READ]: 'read',
	[PERMISSION_CREATE]: 'create',
	[PERMISSION_UPDATE]: 'update',
	[PERMISSION_DELETE]: 'delete',
	[PERMISSION_EXPORT]: 'export',
	[PERMISSION_ADMIN]: 'admin',
} as const;

export const permissionLevelStringToNumberMap = {
	none: PERMISSION_NONE,
	read: PERMISSION_READ,
	create: PERMISSION_CREATE,
	update: PERMISSION_UPDATE,
	delete: PERMISSION_DELETE,
	export: PERMISSION_EXPORT,
	admin: PERMISSION_ADMIN,
} as const;

// a level is a bitmask: one permission row can grant several levels on the same
// object (the Admin role holds read+create+update+delete+export = 62)
export function permissionLevelLabels(level: number): string[] {
	return permissionLevelNumbers
		.filter((value) => value !== PERMISSION_NONE && (level & value) === value)
		.map((value) => permissionLevelNumberToStringMap[value]);
}

export const nilUuid = '00000000-0000-0000-0000-000000000000';
