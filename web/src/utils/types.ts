import { FormElementType } from '@/components/apps/forms/renderer/types';
import { exportableTables, permissionLevelNumbers, permissionObjectTypes } from '@/utils/constants';
import { ReactNode } from 'react';

export type UnionOfObject<T> = T[keyof T];

export type ID = string;
export type StringBoolean = 'on' | 'off';
export type ExplicitAndAll<Universe, Partical> = Partical & Exclude<Universe, Partical>;
export type ExplicitAndAllObject<Partical> = Record<ExplicitAndAll<string, Partical>, any>;

export type DbRow = ExplicitAndAllObject<'id'>;
export type PageSearchParams = { page: number };
export type Option = { value: string; label: ReactNode };

export type NextjsPageProps<Params = {}, SearchParams = {}> = {
	// Next 15: params and searchParams arrive as promises in server components
	params: Promise<Params>;
	searchParams: Promise<SearchParams>;
};

export type ApiResponse<T> = { data: T; message: string; success: boolean };

export type PaginationType = {
	limit: number;
	count: number;
	totalDocs: number;
	page: number;
	hasNextPage: boolean;
	hasPreviousPage: boolean;
};

export type PaginationResponse<T> = PaginationType & { docs: Array<T> };

export type BaseModel = {
	id: ID;
	deleted?: boolean;
	created_at: string;
};

export type CreatedBy = {
	created_by_id?: ID;
};

export type WorkspaceScope = {
	workspace_id: string;
};

export type UpdatedBy = {
	updated_by_id?: ID;
};

export type User = BaseModel & {
	name: string;
	email: string;
	phone?: string;
	deactivated?: boolean;
	avatar?: string;
	role_id?: string | null;
	role_name?: string | null;
};
export type CookieUser = { userId: string; email: string; avatar: string };

export type Workspace = BaseModel &
	CreatedBy & {
		name: string;
		color: string;
		description: string;
	};

export type ExportableTable = (typeof exportableTables)[number];

export type Form = BaseModel &
	WorkspaceScope &
	CreatedBy & {
		title: string;
		description: string;
		form_body: FormElementType[];
		active: boolean;
		submit_text: string;
		cancel_text: string;
		send_response_email: boolean;
		allow_anonymous_responses: boolean;
		allow_multiple_responses: boolean;
		logo_url: string;
		primary_color: string;
		thank_you_message: string;
		redirect_url: string;
		max_responses: number;
		closes_at: string | null;
		one_response_per_email: boolean;
		allow_response_update: boolean;
		notification_rules?: FormNotificationRule[];
	};

// FormNotificationRule routes a response to the listed workspace members when
// its condition matches the answers.
export type FormNotificationRule = {
	condition: WorkflowConditionSet;
	user_ids: string[];
};

export type FormResponseNote = {
	id: ID;
	body: string;
	created_by_id: ID;
	created_at: string;
};

export type FormResponse = BaseModel &
	CreatedBy &
	UpdatedBy & {
		formId: ID;
		response: string | Record<string, string>;
		device_ip?: string;
		status?: string;
		assignee_id?: string | null;
		notes?: FormResponseNote[];
		duplicate_of?: string;
	};

export type WorkspaceInvite = {
	workspace_id: ID;
	invite_id: ID;
	workspace_name: string;
	email: string;
	status: number;
	created_by_id: ID;
};

export type WorkspaceInviteRecord = {
	id: ID;
	workspace_id: ID;
	email: string;
	status: number;
	created_by_id: ID;
	created_at: string;
};

export type TaskStatus = 'todo' | 'in_progress' | 'done' | 'canceled';

export type TaskAssignee = {
	id: ID;
	name: string;
	email: string;
	avatar: string;
};

export type TaskLabel = {
	id: ID;
	workspace_id: ID;
	name: string;
	color: string;
	created_at?: string;
};

export type TaskChecklistItem = {
	id: ID;
	task_id: ID;
	workspace_id: ID;
	text: string;
	done: boolean;
	position: number;
	created_at?: string;
};

export type TaskComment = {
	id: ID;
	task_id: ID;
	workspace_id: ID;
	body: string;
	created_by_id: ID;
	created_at: string;
	updated_at?: string;
	user_name?: string;
	user_avatar?: string;
};

export type TaskAttachment = {
	id: ID;
	task_id: ID;
	workspace_id: ID;
	name: string;
	content_type: string;
	size: number;
	asset_id: string;
	created_by_id: ID;
	created_at: string;
};

export type Task = BaseModel &
	WorkspaceScope & {
		project_id: string | null;
		parent_id: string | null;
		title: string;
		description: string;
		status: TaskStatus;
		priority: number;
		due_date: string | null;
		source_type: string;
		source_id: string | null;
		created_by_id: ID;
		updated_by_id: ID | null;
		updated_at: string;
		assignees?: TaskAssignee[];
		labels?: TaskLabel[];
		subtask_count?: number;
	};

export type TaskDetail = Task & {
	assignees: TaskAssignee[];
	labels: TaskLabel[];
	checklist: TaskChecklistItem[];
	comments: TaskComment[];
	attachments: TaskAttachment[];
	subtasks: Task[];
};

export type ProjectProgress = {
	total: number;
	done: number;
	percent: number;
};

export type ProjectMember = {
	id: ID;
	name: string;
	email: string;
	avatar: string;
};

export type ProjectStatus = 'active' | 'paused' | 'completed' | 'archived';

export type Project = BaseModel &
	WorkspaceScope & {
		name: string;
		description: string;
		status: ProjectStatus;
		target_date: string | null;
		created_by_id: ID;
		updated_by_id: ID | null;
		updated_at: string;
		progress: ProjectProgress;
	};

export type ProjectDetail = Project & {
	members: ProjectMember[];
};

export type PermissionObjectType = (typeof permissionObjectTypes)[number];
export type PermissionLevel = (typeof permissionLevelNumbers)[number];

export type RolePermission = {
	object_type: PermissionObjectType;
	object_id?: ID;
	user_id?: ID;
	level: PermissionLevel;
};

export type Role = BaseModel &
	CreatedBy & {
		name: string;
		description: string;
		// display-only translations; `name`/`description` stay canonical for edits
		display_name?: string;
		display_description?: string;
		permissions: RolePermission[];
	};

export type Activity = {
	id: ID;
	time: string;
	userEmail?: string;
	logLevel: number;
	workspaceId: ID;
	objectType: string;
	code: string;
	data: Record<string, any>;
};

export type CalendarEventParticipant = {
	event_id: ID;
	user_id: ID;
	name: string;
	email: string;
	invite_status: number | null;
};

export type CalendarEvent = BaseModel &
	CreatedBy &
	WorkspaceScope & {
		name: string;
		is_private: boolean;
		start_time: Date;
		end_time: Date;
		recurrence_rule: string;
		description: string;
		location: string | null;
		is_all_day: boolean;
		color: string | null;
		reminder_minutes: number;
		participants: CalendarEventParticipant[];
	};

export type CalendarEventException = Required<CreatedBy> & {
	id: ID;
	event_id: ID;
	occurrence_time: Date;
	action: 0 | 1 | 2; // 0:skip, 1:modify, 2:cancel
};

export type CalendarEventInvite = Required<CreatedBy> & {
	id: ID;
	event_id: ID;
	user_id: ID;
	status: 0 | 1 | 2; // 0:pending, 1:accepted, 2:rejected
	created_at: Date;
};

export type WorkflowTriggerType = 'form_response' | 'task' | 'calendar_event' | 'user_joined' | 'invite_accepted' | 'schedule' | 'manual';

export type WorkflowActionType =
	| 'notify'
	| 'create_task'
	| 'create_event'
	| 'assign_role'
	| 'assign_permission'
	| 'webhook'
	| 'delay'
	| 'branch'
	| 'stop';

export type WorkflowCondition = {
	field: string;
	operator: string;
	value?: unknown;
};

export type WorkflowConditionGroup = {
	match: 'all' | 'any';
	conditions: WorkflowCondition[];
};

export type WorkflowConditionSet = {
	match: 'all' | 'any';
	groups: WorkflowConditionGroup[];
};

export type WorkflowAction = {
	type: WorkflowActionType;
	config: Record<string, unknown>;
};

export type WorkflowNode = {
	id: string;
	type: WorkflowActionType;
	config?: Record<string, unknown>;
	join?: 'all' | 'any';
	position?: { x: number; y: number };
};

export type WorkflowEdge = {
	from: string;
	to: string;
	when?: WorkflowConditionSet;
};

export type WorkflowGraph = {
	nodes: WorkflowNode[];
	edges: WorkflowEdge[];
};

export type Workflow = BaseModel &
	CreatedBy &
	WorkspaceScope &
	UpdatedBy & {
		name: string;
		description: string;
		enabled: boolean;
		trigger_type: WorkflowTriggerType;
		trigger_config: Record<string, unknown>;
		conditions: WorkflowConditionSet;
		actions: WorkflowAction[];
		graph: WorkflowGraph;
		draft?: Partial<WorkflowDefinition>;
		run_count: number;
		last_run_at: string | null;
		last_run_status: WorkflowRunStatus | null;
		last_run_error: string | null;
		updated_at: string;
	};

export type WorkflowActionLog = {
	index: number;
	type: WorkflowActionType;
	status: 'success' | 'failed' | 'waiting';
	input?: Record<string, unknown>;
	output?: Record<string, unknown>;
	error?: string;
	started_at: string;
	finished_at: string;
};

export type WorkflowRunNode = {
	run_id: ID;
	node_id: string;
	status: string;
	attempt: number;
	output: Record<string, unknown> | null;
	error: string | null;
	started_at: string | null;
	finished_at: string | null;
	resume_at: string | null;
};

export type WorkflowRunStatus = 'queued' | 'running' | 'waiting' | 'success' | 'failed' | 'skipped' | 'canceled';

export type WorkflowRun = BaseModel & {
	workflow_id: ID;
	workflow_name?: string;
	workspace_id: ID;
	status: WorkflowRunStatus;
	trigger_type: WorkflowTriggerType;
	trigger_payload: Record<string, unknown>;
	graph_snapshot?: WorkflowGraph;
	source_type: string | null;
	source_id: string | null;
	cancel_requested_at: string | null;
	idempotency_key: string | null;
	actions_snapshot: WorkflowAction[];
	action_log: WorkflowActionLog[];
	next_action_index: number;
	conditions_matched: boolean | null;
	depth: number;
	retry_of: string | null;
	error: string | null;
	started_at: string | null;
	resume_at: string | null;
	finished_at: string | null;
};

export type WorkflowTemplate = {
	id: string;
	name: string;
	description: string;
	category: string;
	trigger_type: WorkflowTriggerType;
	trigger_config: Record<string, unknown>;
	conditions: WorkflowConditionSet;
	actions: WorkflowAction[];
};

export type WorkflowDefinition = {
	trigger_type: WorkflowTriggerType;
	trigger_config: Record<string, unknown>;
	conditions: WorkflowConditionSet;
	actions: WorkflowAction[];
	graph: WorkflowGraph;
};

export type WorkflowVersion = {
	id: ID;
	workflow_id: ID;
	workspace_id: ID;
	definition: WorkflowDefinition;
	created_by_id: ID;
	created_at: string;
};

export type WorkflowAnalytics = {
	workflow_id: ID;
	total_runs: number;
	succeeded: number;
	failed: number;
	canceled: number;
	avg_seconds: number;
	top_errors: Array<{ error: string; failures: number }>;
};

export type WorkflowMeta = {
	triggers: WorkflowTriggerType[];
	actions: WorkflowActionType[];
	operators: string[];
};

export type WorkflowTestAction = {
	type: WorkflowActionType;
	status: string;
	config?: Record<string, unknown>;
	note?: string;
};

export type WorkflowTestConditionCheck = {
	field: string;
	operator: string;
	expected?: unknown;
	actual?: unknown;
	exists: boolean;
};

export type WorkflowTestResult = {
	conditions_matched: boolean;
	failed_conditions?: WorkflowTestConditionCheck[];
	actions: WorkflowTestAction[];
};

export type Agent = {
	id: string;
	workspace_id: string;
	owner_id: string;
	kind: 'builtin' | 'external';
	name: string;
	avatar: string;
	status: 'active' | 'paused' | 'archived';
	approval_policy: 'read_only' | 'ask' | 'act_within_scope';
	created_at: string;
	updated_at: string;
};

export type AgentRun = {
	id: string;
	agent_id: string;
	workspace_id: string;
	owner_id: string;
	trigger: string;
	prompt: string;
	status: 'queued' | 'running' | 'waiting_approval' | 'success' | 'failed' | 'canceled';
	error_code?: string | null;
	created_at: string;
	updated_at: string;
};

export type AgentRunEvent = {
	id: number;
	run_id: string;
	seq: number;
	type: string;
	payload: Record<string, unknown>;
	created_at: string;
};

export type ApprovalCard = {
	approval_id: string;
	owner_id: string;
	created_at: string;
	action_id: string;
	tool_name: string;
	risk: string;
	object_type: string;
	object_id: string;
	run_id: string;
	prompt: string;
	run_status: string;
	agent_id: string;
	agent_name: string;
};

export type ApprovalDetail = {
	approval: { id: string; action_id: string; owner_id: string; status: string; created_at: string };
	action: {
		id: string;
		tool_name: string;
		risk: string;
		object_type: string;
		object_id: string;
		status: string;
		input: unknown;
		diff: Record<string, unknown>;
		undo_expires_at?: string;
	};
	run: { id: string; prompt: string; status: string };
	agent: { id: string; name: string };
};

// shape emitted by the SSE stream endpoint
export type AgentStreamEvent = {
	seq: number;
	type: string;
	payload: Record<string, unknown>;
	createdAt: string;
};

export type AgentAccountUsage = {
	limit: number;
	reserved: number;
	used: number;
	remaining: number;
};

export type AgentUsageUser = {
	id: string;
	user_id: string;
	limit: number;
	reserved: number;
	used: number;
	user_name: string;
	user_email: string;
};

export type AgentUsageAgent = {
	agent_id: string | null;
	agent_name: string;
	used: number;
};

export type AgentUsage = {
	period_start: string;
	pool: AgentAccountUsage;
	my_allowance: AgentAccountUsage;
	background: AgentAccountUsage;
	users?: AgentUsageUser[];
	agents?: AgentUsageAgent[];
};

export type AgentConnection = {
	id: string;
	agent_id: string;
	client_id: string;
	client_name: string;
	user_id: string;
	status: 'active' | 'revoked' | 'suspended';
	scopes: string[];
	tool_call_count: number;
	created_at: string | null;
	last_used_at: string | null;
	revoked_at: string | null;
};

export type WorkspaceAgentPolicy = {
	workspace_id: string;
	enabled: boolean;
	external_policy: 'closed' | 'allowlist' | 'open';
	forbidden_object_types: string[];
	approval_floor: string[];
	pool_limit: number;
	period_start: string;
	background_enabled: boolean;
	background_limit: number;
};

export type AllowedExternalClient = {
	client_id: string;
	client_name: string;
	max_scopes: string[];
	require_approval: boolean;
	status: string;
};

export type PendingExternalClient = {
	id: string;
	name: string;
	redirect_uris: string[];
	created_at: string;
};

export type ExternalClients = {
	allowed: AllowedExternalClient[];
	pending: PendingExternalClient[];
};
