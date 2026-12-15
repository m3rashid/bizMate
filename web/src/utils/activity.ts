import { Activity } from './types';

// Readable labels for the log codes emitted by the Go API. Unknown codes fall
// back to the prettified code, so a new event is never hidden.
const actionLabels: Record<string, string> = {
	user_register: 'Registered',
	user_login: 'Logged in',
	user_logout: 'Logged out',
	forgot_password: 'Requested a password reset',
	reset_password: 'Reset the password',
	verify_email: 'Verified the email address',
	resend_verification_email: 'Requested a verification email',
	create_workspace: 'Created the workspace',
	update_workspace: 'Updated the workspace',
	delete_workspace: 'Deleted the workspace',
	transfer_workspace_ownership: 'Transferred workspace ownership',
	leave_workspace: 'Left the workspace',
	remove_user_from_workspace: 'Removed a member',
	send_workspace_invite: 'Sent an invite',
	accept_workspace_invite: 'Accepted an invite',
	reject_workspace_invite: 'Rejected an invite',
	revoke_workspace_invite: 'Revoked an invite',
	create_form: 'Created a form',
	update_form: 'Updated a form',
	delete_form: 'Deleted a form',
	update_form_body: 'Edited a form',
	create_form_response: 'Received a form response',
	export_form_responses: 'Exported form responses',
	create_event: 'Created a calendar event',
	update_event: 'Updated a calendar event',
	delete_event: 'Deleted a calendar event',
	create_role: 'Created a role',
	update_role: 'Updated a role',
	delete_role: 'Deleted a role',
	create_workflow: 'Created a workflow',
	update_workflow: 'Updated a workflow',
	delete_workflow: 'Deleted a workflow',
	run_workflow: 'Ran a workflow',
	retry_workflow_run: 'Retried a workflow run',
	add_user_to_role: 'Assigned a role',
	remove_user_from_role: 'Removed a role',
	add_bare_permission_to_user: 'Granted a permission',
	remove_bare_permission_from_user: 'Revoked a permission',
	update_profile: 'Updated the profile',
	change_password: 'Changed the password',
	change_email: 'Changed the email address',
	delete_account: 'Deleted the account',
	revoke_session: 'Revoked a session',
	setup_2fa: 'Started two-factor setup',
	enable_2fa: 'Enabled two-factor authentication',
	disable_2fa: 'Disabled two-factor authentication',
	regenerate_recovery_codes: 'Regenerated recovery codes',
	two_factor_login: 'Failed a two-factor login',
	add_passkey: 'Added a passkey',
	remove_passkey: 'Removed a passkey',
	passkey_login: 'Signed in with a passkey',
	agent_created: 'Created an agent',
	agent_run_proposed: 'Agent run proposed',
	agent_run_started: 'Agent run started',
	agent_run_completed: 'Agent run completed',
	agent_run_failed: 'Agent run failed',
	agent_paused: 'Paused an agent',
	agent_resumed: 'Resumed an agent',
	agent_archived: 'Archived an agent',
	agent_scopes_updated: 'Updated agent scopes',
	agent_policy_updated: 'Updated the agent policy',
	agent_connection_created: 'Connected an external agent',
	agent_connection_revoked: 'Revoked an external agent',
	agent_action_proposed: 'Agent proposed an action',
	agent_action_approved: 'Approved an agent action',
	agent_action_rejected: 'Rejected an agent action',
	agent_action_executed: 'Agent executed an action',
	agent_action_undone: 'Undid an agent action',
	agent_budget_threshold: 'Agent budget threshold reached',
};

export const knownActivityCodes = Object.keys(actionLabels);

export function humanizeActivityCode(code: string) {
	if (actionLabels[code]) return actionLabels[code];
	return code
		.split('_')
		.filter(Boolean)
		.map((word) => word.charAt(0).toUpperCase() + word.slice(1))
		.join(' ');
}

function firstString(data: Record<string, unknown>, keys: string[]) {
	for (const key of keys) {
		const value = data?.[key];
		if (typeof value === 'string' && value) return value;
	}
	return undefined;
}

export function activityDetail(activity: Activity) {
	return firstString(activity.data ?? {}, ['title', 'name', 'role_name', 'email', 'new_email']);
}

export function activityTarget(activity: Activity, workspaceId: string): { label: string; href: string } | null {
	const data = activity.data ?? {};
	const formId = firstString(data, ['formId', 'form_id', 'id']);

	switch (activity.objectType) {
		case 'form':
			return formId
				? { label: 'Open form', href: `/app/${workspaceId}/forms/${formId}` }
				: { label: 'Open forms', href: `/app/${workspaceId}/forms?page=1` };
		case 'form_responses':
			return formId
				? { label: 'Open responses', href: `/app/${workspaceId}/forms/${formId}/responses` }
				: { label: 'Open forms', href: `/app/${workspaceId}/forms?page=1` };
		case 'role': {
			const roleId = firstString(data, ['role_id', 'roleId']);
			return roleId
				? { label: 'Open role', href: `/app/${workspaceId}/hr/edit-role/${roleId}` }
				: { label: 'Open roles', href: `/app/${workspaceId}/hr?tab=roles&page=1` };
		}
		case 'workspace_invite':
			return { label: 'Open invitations', href: `/app/${workspaceId}/hr?tab=invitations` };
		case 'calendar_event':
			return { label: 'Open calendar', href: `/app/${workspaceId}/calendar` };
		case 'user':
			return { label: 'Open users', href: `/app/${workspaceId}/hr?tab=users&page=1` };
		case 'workspace':
			return { label: 'Open workspace settings', href: `/app/${workspaceId}/admin?tab=workspace` };
		case 'activity':
			return { label: 'Open activity', href: `/app/${workspaceId}/admin?tab=activity` };
		default:
			return null;
	}
}
