import type * as Domain from '@/api/generated/domain';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import type {
	Form as GeneratedForm,
	PermissionLevel,
	PermissionObjectType,
	Project as GeneratedProject,
	ProjectDetail as GeneratedProjectDetail,
	Role as GeneratedRole,
	RolePermission as GeneratedRolePermission,
	Task as GeneratedTask,
	TaskDetail as GeneratedTaskDetail,
	TaskListItem as GeneratedTaskListItem,
	TaskStatus,
	ProjectStatus,
	Workflow as GeneratedWorkflow,
	WorkflowRun as GeneratedWorkflowRun,
	WorkflowRunListItem as GeneratedWorkflowRunListItem,
	WorkflowTemplate as GeneratedWorkflowTemplate,
	WorkspaceAgentPolicy as GeneratedWorkspaceAgentPolicy,
} from '@/api/generated/contracts';
import { exportableTables } from '@/utils/constants';
import { ReactNode } from 'react';

export type { TaskStatus, ProjectStatus } from '@/api/generated/contracts';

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

export type { ApiResponse, PaginationResponse } from '@/api/generated/contracts';
import type { PaginationResponse as GeneratedPaginationResponse } from '@/api/generated/contracts';

// page metadata without the documents, derived from the contract
export type PaginationType = Omit<GeneratedPaginationResponse<unknown>, 'docs'>;

export type { WorkspaceUser as User } from '@/api/generated/contracts';
export type CookieUser = { userId: string; email: string; avatar: string };

export type { Workspace, WorkspaceInvite, WorkspaceInviteRecord } from '@/api/generated/contracts';

export type ExportableTable = (typeof exportableTables)[number];

// The API contract is generated from bizMate/contracts; the element tree and
// routing rules keep the designer's own union types on top of it.
export type Form = Omit<GeneratedForm, 'form_body' | 'notification_rules'> & {
	form_body: FormElementType[];
	notification_rules?: FormNotificationRule[];
};

// FormNotificationRule routes a response to the listed workspace members when
// its condition matches the answers.
export type FormNotificationRule = Omit<Domain.FormNotificationRule, 'condition'> & { condition: WorkflowConditionSet };

export type { FormResponse, FormResponseNote } from '@/api/generated/contracts';

export type { TaskAssignee, TaskLabel, TaskChecklistItem, TaskComment, TaskAttachment } from '@/api/generated/contracts';

// tygo cannot emit a string-literal union; the Go contract types status as
// string and the tasks service enforces this set.

// The API contract types the task row and the task list row separately; the web
// app treats both as a Task, with the list extras optional.
export type Task = GeneratedTask &
	Partial<Pick<GeneratedTaskListItem, 'assignees' | 'labels' | 'subtask_count'>> & {
		status: TaskStatus;
	};

// Subtasks are plain task rows, so they get the same status refinement.
export type TaskDetail = Omit<GeneratedTaskDetail, 'subtasks'> & {
	status: TaskStatus;
	subtasks: Task[];
};

export type { ProjectProgress, ProjectMember } from '@/api/generated/contracts';

// tygo cannot emit a string-literal union; the Go contract types status as
// string and the projects service enforces this set.

export type Project = GeneratedProject & {
	status: ProjectStatus;
};

export type ProjectDetail = GeneratedProjectDetail & {
	status: ProjectStatus;
};

export type { PermissionLevel, PermissionObjectType };

// The API always sends object_id/user_id, but the role editor also builds
// request entries without them.
export type RolePermission = Omit<GeneratedRolePermission, 'object_id' | 'user_id'> & {
	object_id?: ID;
	user_id?: ID;
};

// display_name/display_description are display-only translations; `name` and
// `description` stay canonical for edits. The editor keeps the looser
// request-shaped permissions.
export type Role = Omit<GeneratedRole, 'permissions'> & {
	permissions: RolePermission[];
};

export type { Activity, BarePermission } from '@/api/generated/contracts';

// Times arrive as RFC3339 strings (tygo emits time.Time as any); views parse them at the boundary.
export type { CalendarEventParticipant, CalendarEvent, CalendarEventException, CalendarEventInvite } from '@/api/generated/contracts';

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

// The designer works with the generated domain JSON types refined by the
// literal unions the Go contract cannot express (it types these as string).
export type WorkflowCondition = Domain.WorkflowCondition;

export type WorkflowConditionGroup = Omit<Domain.WorkflowConditionGroup, 'match' | 'conditions'> & {
	match: 'all' | 'any';
	conditions: WorkflowCondition[];
};

export type WorkflowConditionSet = Omit<Domain.WorkflowConditionSet, 'match' | 'groups'> & {
	match: 'all' | 'any';
	groups: WorkflowConditionGroup[];
};

export type WorkflowAction = Omit<Domain.WorkflowAction, 'type' | 'config'> & {
	type: WorkflowActionType;
	config: Record<string, unknown>;
};

export type WorkflowNode = Omit<Domain.WorkflowNode, 'type' | 'config' | 'join'> & {
	type: WorkflowActionType;
	config?: Record<string, unknown>;
	join?: 'all' | 'any';
};

export type WorkflowEdge = Omit<Domain.WorkflowEdge, 'when'> & { when?: WorkflowConditionSet };

export type WorkflowGraph = Omit<Domain.WorkflowGraph, 'nodes' | 'edges'> & {
	nodes: WorkflowNode[];
	edges: WorkflowEdge[];
};

// tygo emits the trigger as string; the app's trigger helpers are keyed by this union.
export type Workflow = GeneratedWorkflow & { trigger_type: WorkflowTriggerType };

export type { WorkflowRunNode } from '@/api/generated/contracts';

export type WorkflowRunStatus = 'queued' | 'running' | 'waiting' | 'success' | 'failed' | 'skipped' | 'canceled';

// The run list endpoint adds the workflow name the single-run endpoint omits.
export type WorkflowRun = GeneratedWorkflowRun & Partial<Pick<GeneratedWorkflowRunListItem, 'workflow_name'>>;

export type WorkflowTemplate = GeneratedWorkflowTemplate & { trigger_type: WorkflowTriggerType };

export type {
	WorkflowAnalytics,
	WorkflowDefinition,
	WorkflowMeta,
	WorkflowTestAction,
	WorkflowTestConditionCheck,
	WorkflowTestResult,
	WorkflowVersion,
} from '@/api/generated/contracts';

export type {
	Agent,
	AgentAccountUsage,
	AgentConnection,
	AgentRun,
	AgentRunEvent,
	AgentStreamEvent,
	AgentUsage,
	AgentUsageAgent,
	AgentUsageUser,
	AllowedExternalClient,
	ApprovalCard,
	ApprovalDetail,
	ExternalClients,
	PendingExternalClient,
} from '@/api/generated/contracts';

// tygo emits the policy as string; validExternalPolicies in the agents service enforces this set.
export type WorkspaceAgentPolicy = GeneratedWorkspaceAgentPolicy & { external_policy: 'closed' | 'allowlist' | 'open' };
