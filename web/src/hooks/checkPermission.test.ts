import { checkPermission } from './checkPermission';
import { PERMISSION_ADMIN, PERMISSION_CREATE, PERMISSION_READ, PERMISSION_UPDATE } from '@/utils/constants';
import { RolePermission } from '@/utils/types';
import { describe, expect, it } from 'vitest';

function perm(object_type: string, level: number): RolePermission {
	return { user_id: 'u1', object_type: object_type as RolePermission['object_type'], level: level as RolePermission['level'] };
}

describe('checkPermission', () => {
	it('denies when the user has no permissions', () => {
		expect(checkPermission([], { object_type: 'form', level: PERMISSION_READ })).toBe(false);
	});

	it('grants everything to a workspace admin', () => {
		const permissions = [perm('workspace', PERMISSION_ADMIN)];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(true);
		expect(checkPermission(permissions, { object_type: 'role', level: PERMISSION_CREATE })).toBe(true);
	});

	it('grants only levels the user actually holds', () => {
		const permissions = [perm('form', PERMISSION_READ)];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(true);
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_CREATE })).toBe(false);
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_UPDATE })).toBe(false);
	});

	it('grants when a combined level contains the required bit', () => {
		const permissions = [perm('form', PERMISSION_READ | PERMISSION_CREATE)];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(true);
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_CREATE })).toBe(true);
	});

	it('ignores permissions for other object types', () => {
		const permissions = [perm('role', PERMISSION_READ)];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(false);
	});

	it('does not treat object-specific grants as workspace-wide', () => {
		const permissions = [{ ...perm('form', PERMISSION_READ), object_id: '00000000-0000-0000-0000-000000000001' }];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(false);
	});

	it('does not treat an object-specific workspace admin grant as workspace admin', () => {
		const permissions = [{ ...perm('workspace', PERMISSION_ADMIN), object_id: '00000000-0000-0000-0000-000000000001' }];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(false);
	});

	it('does not let a non-workspace admin level bypass other levels', () => {
		const permissions = [perm('form', PERMISSION_ADMIN)];
		expect(checkPermission(permissions, { object_type: 'form', level: PERMISSION_READ })).toBe(false);
	});
});
