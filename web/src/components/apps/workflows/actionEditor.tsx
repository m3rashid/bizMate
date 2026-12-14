"use client";

import { ConditionSetEditor } from "./conditionEditor";
import {
  actionOptions,
  permissionLevelOptions,
  permissionObjectTypeOptions,
} from "./meta";
import { useGetAllRolesQuery } from "@/api/permissions/client";
import { useGetProjects } from "@/api/projects/client";
import {
  useGetWorkspaceMembersQuery,
  workspaceMemberOptions,
} from "@/api/workspaces/client";
import { Button } from "@/components/lib/button";
import { Input } from "@/components/lib/input";
import { MultiSelectInput } from "@/components/lib/multiSelectInput";
import { SingleSelectInput } from "@/components/lib/singleSelectInput";
import { TextAreaInput } from "@/components/lib/textAreaInput";
import {
  WorkflowAction,
  WorkflowActionType,
  WorkflowConditionSet,
} from "@/utils/types";
import ArrowDownIcon from "@heroicons/react/24/outline/ArrowDownIcon";
import ArrowUpIcon from "@heroicons/react/24/outline/ArrowUpIcon";
import PlusIcon from "@heroicons/react/24/outline/PlusIcon";
import TrashIcon from "@heroicons/react/24/outline/TrashIcon";
import { useTranslation } from "react-i18next";

const defaultConfigs: Record<WorkflowActionType, Record<string, unknown>> = {
  notify: { title: "", body: "", link: "", user_ids: [] },
  create_task: {
    title: "",
    description: "",
    status: "todo",
    priority: 0,
    due_in_days: 0,
    assignee_ids: [],
  },
  create_event: {
    name: "",
    description: "",
    start_time: "",
    duration_minutes: 30,
    attendee_ids: [],
  },
  assign_role: { user_id: "", role_id: "" },
  assign_permission: { user_id: "", object_type: "", level: 2 },
  webhook: { url: "" },
  delay: { minutes: 5 },
  branch: { condition: { match: "all", groups: [] }, then: [], else: [] },
  stop: {},
};

// The browser's zone is the one the event author means by a bare date, so a
// new event action starts with it instead of UTC.
function defaultConfig(type: WorkflowActionType): Record<string, unknown> {
  const config = { ...defaultConfigs[type] };
  if (type === "create_event") {
    config.timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  }
  return config;
}

export function ActionListEditor(props: {
  actions: WorkflowAction[];
  onChange: (actions: WorkflowAction[]) => void;
  workspaceId: string;
  depth?: number;
  fieldSuggestions?: string[];
  errors?: Record<string, string>;
  pathPrefix?: string;
}) {
  const { t } = useTranslation();
  const depth = props.depth ?? 0;
  const pathPrefix = props.pathPrefix ?? "actions";
  const { data: members } = useGetWorkspaceMembersQuery(props.workspaceId);
  const { data: roles } = useGetAllRolesQuery(props.workspaceId);
  const { data: projects } = useGetProjects(props.workspaceId, { limit: 100 });
  const memberOptions = workspaceMemberOptions(members?.data ?? []);
  const roleOptions = (roles?.data?.docs ?? []).map((role) => ({
    value: role.id,
    label: role.name,
  }));
  const projectOptions = [
    { value: "", label: t("No project") },
    ...(projects?.data?.docs ?? []).map((project) => ({
      value: project.id,
      label: project.name,
    })),
  ];

  function update(index: number, action: WorkflowAction) {
    props.onChange(
      props.actions.map((item, i) => (i === index ? action : item)),
    );
  }

  function setConfig(index: number, key: string, value: unknown) {
    update(index, {
      ...props.actions[index],
      config: { ...props.actions[index].config, [key]: value },
    });
  }

  function move(index: number, direction: -1 | 1) {
    const target = index + direction;
    if (target < 0 || target >= props.actions.length) return;
    const next = [...props.actions];
    [next[index], next[target]] = [next[target], next[index]];
    props.onChange(next);
  }

  function add() {
    props.onChange([
      ...props.actions,
      { type: "notify", config: defaultConfig("notify") },
    ]);
  }

  return (
    <div className="flex flex-col gap-3">
      {props.actions.map((action, index) => (
        <div key={index} className="border-cardBorder rounded-md border p-3">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1 text-sm font-medium text-disabled">
              #{index + 1}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <SingleSelectInput
                name={`action-type-${index}`}
                value={action.type}
                options={actionOptions(t, depth === 0)}
                onChange={(value) =>
                  update(index, {
                    type: value as WorkflowActionType,
                    config: defaultConfig(value as WorkflowActionType),
                  })
                }
              />
              <Button
                type="button"
                variant="simple"
                size="small"
                aria-label={t("Move action up")}
                onClick={() => move(index, -1)}
                disabled={index === 0}
                LeftIcon={<ArrowUpIcon className="h-4 w-4" />}
              >
                {t("Up")}
              </Button>
              <Button
                type="button"
                variant="simple"
                size="small"
                aria-label={t("Move action down")}
                onClick={() => move(index, 1)}
                disabled={index === props.actions.length - 1}
                LeftIcon={<ArrowDownIcon className="h-4 w-4" />}
              >
                {t("Down")}
              </Button>
              <Button
                type="button"
                variant="simple"
                size="small"
                onClick={() =>
                  props.onChange(props.actions.filter((_, i) => i !== index))
                }
                LeftIcon={<TrashIcon className="h-4 w-4" />}
              >
                {t("Remove")}
              </Button>
            </div>
          </div>

          <ActionConfigFields
            action={action}
            workspaceId={props.workspaceId}
            depth={depth}
            pathPrefix={`${pathPrefix}.${index}`}
            fieldSuggestions={props.fieldSuggestions}
            errors={props.errors}
            memberOptions={memberOptions}
            roleOptions={roleOptions}
            projectOptions={projectOptions}
            setConfig={(key, value) => setConfig(index, key, value)}
            setAction={(next) => update(index, next)}
          />
          {props.errors?.[`${pathPrefix}.${index}`] ? (
            <p className="mt-2 text-xs text-danger">
              {t(props.errors[`${pathPrefix}.${index}`])}
            </p>
          ) : null}
        </div>
      ))}

      <Button
        type="button"
        variant="simple"
        size="small"
        onClick={add}
        LeftIcon={<PlusIcon className="h-4 w-4" />}
      >
        {t("Add action")}
      </Button>
    </div>
  );
}

function ActionConfigFields(props: {
  action: WorkflowAction;
  workspaceId: string;
  depth: number;
  pathPrefix: string;
  fieldSuggestions?: string[];
  errors?: Record<string, string>;
  memberOptions: Array<{ value: string; label: string }>;
  roleOptions: Array<{ value: string; label: string }>;
  projectOptions: Array<{ value: string; label: string }>;
  setConfig: (key: string, value: unknown) => void;
  setAction: (action: WorkflowAction) => void;
}) {
  const { t } = useTranslation();
  const config = props.action.config;

  switch (props.action.type) {
    case "notify":
      return (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Input
            label={t("Title")}
            value={String(config.title ?? "")}
            onChange={(e) => props.setConfig("title", e.target.value)}
          />
          <Input
            label={t("Link")}
            placeholder="/app/…"
            value={String(config.link ?? "")}
            onChange={(e) => props.setConfig("link", e.target.value)}
          />
          <div className="sm:col-span-2">
            <TextAreaInput
              label={t("Body")}
              rows={2}
              value={String(config.body ?? "")}
              onChange={(e) => props.setConfig("body", e.target.value)}
            />
          </div>
          <div className="sm:col-span-2">
            <MultiSelectInput
              label={t("Notify")}
              options={props.memberOptions}
              value={toArray(config.user_ids)}
              onChange={(value) => props.setConfig("user_ids", value)}
            />
            <p className="mt-1 text-xs text-disabled">
              {t("Leave empty to notify the workflow owner.")}
            </p>
          </div>
        </div>
      );

    case "create_task":
      return (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Input
            label={t("Task title")}
            value={String(config.title ?? "")}
            onChange={(e) => props.setConfig("title", e.target.value)}
          />
          <SingleSelectInput
            label={t("Status")}
            value={String(config.status ?? "todo")}
            options={[
              { value: "todo", label: t("To do") },
              { value: "in_progress", label: t("In progress") },
              { value: "done", label: t("Done") },
              { value: "canceled", label: t("Canceled") },
            ]}
            onChange={(value) => props.setConfig("status", value)}
          />
          <div className="sm:col-span-2">
            <TextAreaInput
              label={t("Description")}
              rows={2}
              value={String(config.description ?? "")}
              onChange={(e) => props.setConfig("description", e.target.value)}
            />
          </div>
          <SingleSelectInput
            label={t("Priority")}
            value={String(config.priority ?? 0)}
            options={[
              { value: "0", label: t("No priority") },
              { value: "1", label: t("Urgent") },
              { value: "2", label: t("High") },
              { value: "3", label: t("Medium") },
              { value: "4", label: t("Low") },
            ]}
            onChange={(value) => props.setConfig("priority", Number(value))}
          />
          <Input
            label={t("Due in days")}
            type="number"
            min={0}
            value={String(config.due_in_days ?? 0)}
            onChange={(e) =>
              props.setConfig("due_in_days", Number(e.target.value))
            }
          />
          <MultiSelectInput
            label={t("Assignees")}
            options={props.memberOptions}
            value={toArray(config.assignee_ids)}
            onChange={(value) => props.setConfig("assignee_ids", value)}
          />
          <SingleSelectInput
            label={t("Project")}
            value={String(config.project_id ?? "")}
            options={props.projectOptions}
            onChange={(value) => props.setConfig("project_id", value)}
          />
        </div>
      );

    case "create_event":
      return (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Input
            label={t("Event name")}
            value={String(config.name ?? "")}
            onChange={(e) => props.setConfig("name", e.target.value)}
          />
          <Input
            label={t("Start time")}
            placeholder="{{response.meeting_time}}"
            value={String(config.start_time ?? "")}
            onChange={(e) => props.setConfig("start_time", e.target.value)}
          />
          <Input
            label={t("Timezone")}
            placeholder="UTC"
            value={String(config.timezone ?? "")}
            onChange={(e) => props.setConfig("timezone", e.target.value)}
          />
          <div className="sm:col-span-2">
            <TextAreaInput
              label={t("Description")}
              rows={2}
              value={String(config.description ?? "")}
              onChange={(e) => props.setConfig("description", e.target.value)}
            />
          </div>
          <Input
            label={t("Duration in minutes")}
            type="number"
            min={5}
            value={String(config.duration_minutes ?? 30)}
            onChange={(e) =>
              props.setConfig("duration_minutes", Number(e.target.value))
            }
          />
          <MultiSelectInput
            label={t("Attendees")}
            options={props.memberOptions}
            value={toArray(config.attendee_ids)}
            onChange={(value) => props.setConfig("attendee_ids", value)}
          />
          <p className="text-xs text-disabled sm:col-span-2">
            {t(
              "Start time can use trigger fields, e.g. a form's date answer. A bare date books at 09:00; the timezone applies when the value has no offset.",
            )}
          </p>
        </div>
      );

    case "assign_role":
      return (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <SingleSelectInput
            label={t("User")}
            value={String(config.user_id ?? "")}
            options={props.memberOptions}
            onChange={(value) => props.setConfig("user_id", value)}
          />
          <SingleSelectInput
            label={t("Role")}
            value={String(config.role_id ?? "")}
            options={props.roleOptions}
            onChange={(value) => props.setConfig("role_id", value)}
          />
        </div>
      );

    case "assign_permission":
      return (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <SingleSelectInput
            label={t("User")}
            value={String(config.user_id ?? "")}
            options={props.memberOptions}
            onChange={(value) => props.setConfig("user_id", value)}
          />
          <SingleSelectInput
            label={t("Object type")}
            value={String(config.object_type ?? "")}
            options={permissionObjectTypeOptions(t)}
            onChange={(value) => props.setConfig("object_type", value)}
          />
          <SingleSelectInput
            label={t("Level")}
            value={String(config.level ?? 2)}
            options={permissionLevelOptions(t)}
            onChange={(value) => props.setConfig("level", Number(value))}
          />
        </div>
      );

    case "webhook":
      return (
        <div className="flex flex-col gap-1">
          <Input
            label={t("Webhook URL")}
            placeholder="https://"
            value={String(config.url ?? "")}
            onChange={(e) => props.setConfig("url", e.target.value)}
          />
          <p className="text-xs text-disabled">
            {t("A POST with the trigger payload is sent to this URL.")}
          </p>
        </div>
      );

    case "delay":
      return (
        <Input
          label={t("Wait for minutes")}
          type="number"
          min={1}
          value={String(config.minutes ?? 5)}
          onChange={(e) => props.setConfig("minutes", Number(e.target.value))}
        />
      );

    case "branch": {
      const condition = config.condition as WorkflowConditionSet | undefined;
      return (
        <div className="flex flex-col gap-4">
          <div>
            <div className="mb-2 text-sm font-medium">{t("If")}</div>
            <ConditionSetEditor
              value={{
                match: condition?.match ?? "all",
                groups: condition?.groups ?? [],
              }}
              onChange={(value) => props.setConfig("condition", value)}
              fieldSuggestions={props.fieldSuggestions}
              errors={props.errors}
              pathPrefix={`${props.pathPrefix}.condition`}
            />
            <p className="mt-1 text-xs text-disabled">
              {t(
                "Use steps.<n>.<field> to test an earlier action's result, e.g. steps.1.task_id.",
              )}
            </p>
          </div>
          <div>
            <div className="mb-2 text-sm font-medium">{t("Then")}</div>
            <ActionListEditor
              actions={toActions(config.then)}
              onChange={(actions) => props.setConfig("then", actions)}
              workspaceId={props.workspaceId}
              depth={props.depth + 1}
              fieldSuggestions={props.fieldSuggestions}
              errors={props.errors}
              pathPrefix={`${props.pathPrefix}.then`}
            />
          </div>
          <div>
            <div className="mb-2 text-sm font-medium">{t("Otherwise")}</div>
            <ActionListEditor
              actions={toActions(config.else)}
              onChange={(actions) => props.setConfig("else", actions)}
              workspaceId={props.workspaceId}
              depth={props.depth + 1}
              fieldSuggestions={props.fieldSuggestions}
              errors={props.errors}
              pathPrefix={`${props.pathPrefix}.else`}
            />
          </div>
        </div>
      );
    }

    case "stop":
      return (
        <p className="text-sm text-disabled">{t("The run stops here.")}</p>
      );

    default:
      return null;
  }
}

function toArray(value: unknown): string[] {
  return Array.isArray(value) ? value.map((item) => String(item)) : [];
}

function toActions(value: unknown): WorkflowAction[] {
  return Array.isArray(value) ? (value as WorkflowAction[]) : [];
}

// One action's config fields with their own data, for editors that do not use
// the action list (the graph node inspector).
export function SingleActionEditor(props: {
  action: WorkflowAction;
  onChange: (action: WorkflowAction) => void;
  workspaceId: string;
  fieldSuggestions?: string[];
}) {
  const { t } = useTranslation();
  const { data: members } = useGetWorkspaceMembersQuery(props.workspaceId);
  const { data: roles } = useGetAllRolesQuery(props.workspaceId);
  const { data: projects } = useGetProjects(props.workspaceId, { limit: 100 });

  return (
    <ActionConfigFields
      action={props.action}
      workspaceId={props.workspaceId}
      depth={0}
      pathPrefix="node"
      fieldSuggestions={props.fieldSuggestions}
      memberOptions={workspaceMemberOptions(members?.data ?? [])}
      roleOptions={(roles?.data?.docs ?? []).map((role) => ({
        value: role.id,
        label: role.name,
      }))}
      projectOptions={[
        { value: "", label: t("No project") },
        ...(projects?.data?.docs ?? []).map((project) => ({
          value: project.id,
          label: project.name,
        })),
      ]}
      setConfig={(key, value) =>
        props.onChange({
          ...props.action,
          config: { ...props.action.config, [key]: value },
        })
      }
      setAction={props.onChange}
    />
  );
}
