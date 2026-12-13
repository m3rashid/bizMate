"use client";

import { WorkflowBuilder } from "./builder";
import { runStatusLabel, triggerOptions, triggerSummary } from "./meta";
import { WorkflowRunHistory } from "./runHistory";
import { WorkflowAnalyticsDrawer } from "./workflowAnalytics";
import { WorkflowTemplateGallery } from "./templateGallery";
import { apiClient } from "@/api/config";
import { queryKeys } from "@/api/queryKeys";
import {
  useDeleteWorkflowMutation,
  useRunWorkflowMutation,
  useToggleWorkflowMutation,
} from "@/api/workflows/client";
import { Button } from "@/components/lib/button";
import { CardActions } from "@/components/lib/cardActions";
import { CardList } from "@/components/lib/cardList";
import { EmptyState } from "@/components/lib/emptyState";
import { Input } from "@/components/lib/input";
import { UnAuthorizedPage } from "@/components/lib/notFound";
import { SingleSelectInput } from "@/components/lib/singleSelectInput";
import { useFormatDateTime } from "@/hooks/dateLocale";
import { useSearchParamsState } from "@/hooks/helpers";
import { usePermission } from "@/hooks/permission";
import {
  PERMISSION_CREATE,
  PERMISSION_DELETE,
  PERMISSION_READ,
  PERMISSION_UPDATE,
} from "@/utils/constants";
import {
  ApiResponse,
  Form,
  PaginationResponse,
  Workflow,
  WorkflowTemplate,
} from "@/utils/types";
import BoltIcon from "@heroicons/react/24/outline/BoltIcon";
import ChartBarIcon from "@heroicons/react/24/outline/ChartBarIcon";
import ClockIcon from "@heroicons/react/24/outline/ClockIcon";
import PencilSquareIcon from "@heroicons/react/24/outline/PencilSquareIcon";
import PlayIcon from "@heroicons/react/24/outline/PlayIcon";
import PlusIcon from "@heroicons/react/24/outline/PlusIcon";
import Squares2X2Icon from "@heroicons/react/24/outline/Squares2X2Icon";
import TrashIcon from "@heroicons/react/24/outline/TrashIcon";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export function ListWorkflows(props: { workspaceId: string }) {
  const { t } = useTranslation();
  const { hasPermission } = usePermission();
  const [builderOpen, setBuilderOpen] = useState(false);
  const [editing, setEditing] = useState<Workflow | null>(null);
  const [templateDraft, setTemplateDraft] = useState<WorkflowTemplate | null>(
    null,
  );
  const [templatesOpen, setTemplatesOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [analyticsOpen, setAnalyticsOpen] = useState(false);
  const [historyWorkflowId, setHistoryWorkflowId] = useState<
    string | undefined
  >(undefined);
  const {
    mutate: runWorkflow,
    isPending: running,
    variables: runningWorkflowId,
  } = useRunWorkflowMutation(props.workspaceId, {
    onViewRun: (run) => {
      setHistoryWorkflowId(run.workflow_id);
      setHistoryOpen(true);
    },
  });
  const { mutate: deleteWorkflow } = useDeleteWorkflowMutation(
    props.workspaceId,
  );
  const {
    mutate: toggleWorkflow,
    isPending: toggling,
    variables: togglingWorkflow,
  } = useToggleWorkflowMutation(props.workspaceId);
  const canRead = hasPermission("workflow", PERMISSION_READ);
  const { data: forms } = useQuery({
    queryKey: [queryKeys.forms, props.workspaceId, "picker"],
    queryFn: () =>
      apiClient<ApiResponse<PaginationResponse<Form>>>(
        `/${props.workspaceId}/forms/all?page=1&limit=100`,
      ),
    enabled: canRead,
  });
  const formTitles = Object.fromEntries(
    (forms?.data?.docs ?? []).map((form) => [form.id, form.title]),
  );

  // filters live in component state: paging only changes the URL, so they
  // survive it, and every change goes back to page 1
  const [filters, setFilters] = useState<{
    search?: string;
    enabled?: string;
    triggerType?: string;
  }>({});
  const [searchInput, setSearchInput] = useState("");
  const [page, setPage] = useSearchParamsState("page", "1");

  function applyFilters(next: Partial<typeof filters>) {
    setFilters((prev) => ({ ...prev, ...next }));
    if (page !== "1") setPage("1");
  }

  useEffect(() => {
    const timer = setTimeout(() => {
      setFilters((prev) =>
        prev.search === (searchInput || undefined)
          ? prev
          : { ...prev, search: searchInput || undefined },
      );
      if (page !== "1") setPage("1");
    }, 400);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchInput]);

  const hasFilters = Boolean(
    filters.search || filters.enabled || filters.triggerType || searchInput,
  );

  if (!canRead) return <UnAuthorizedPage />;

  const canCreate = hasPermission("workflow", PERMISSION_CREATE);
  const canUpdate = hasPermission("workflow", PERMISSION_UPDATE);
  const canDelete = hasPermission("workflow", PERMISSION_DELETE);

  return (
    <>
      <WorkflowBuilder
        open={builderOpen}
        setOpen={(open) => {
          setBuilderOpen(open);
          if (!open) {
            setEditing(null);
            setTemplateDraft(null);
          }
        }}
        workspaceId={props.workspaceId}
        workflow={editing}
        template={templateDraft}
      />
      <WorkflowTemplateGallery
        open={templatesOpen}
        setOpen={setTemplatesOpen}
        workspaceId={props.workspaceId}
        onUse={(template) => {
          setTemplatesOpen(false);
          setEditing(null);
          setTemplateDraft(template);
          setBuilderOpen(true);
        }}
      />
      <WorkflowRunHistory
        open={historyOpen}
        setOpen={setHistoryOpen}
        workspaceId={props.workspaceId}
        workflowId={historyWorkflowId}
      />
      <WorkflowAnalyticsDrawer
        open={analyticsOpen}
        setOpen={setAnalyticsOpen}
        workspaceId={props.workspaceId}
      />

      <div className="mb-3 grid grid-cols-1 items-end gap-2 sm:grid-cols-[1fr_auto_auto_auto]">
        <Input
          name="search"
          placeholder={t("Search workflows")}
          value={searchInput}
          onChange={(e) => setSearchInput(e.target.value)}
        />
        <SingleSelectInput
          name="enabled-filter"
          label={t("Enabled")}
          value={filters.enabled ?? ""}
          options={[
            { value: "", label: t("All") },
            { value: "true", label: t("Enabled") },
            { value: "false", label: t("Disabled") },
          ]}
          onChange={(value) => applyFilters({ enabled: value || undefined })}
        />
        <SingleSelectInput
          name="trigger-filter"
          label={t("Trigger")}
          value={filters.triggerType ?? ""}
          options={[{ value: "", label: t("All") }, ...triggerOptions(t)]}
          onChange={(value) =>
            applyFilters({ triggerType: value || undefined })
          }
        />
        <Button
          size="small"
          variant="simple"
          disabled={!hasFilters}
          onClick={() => {
            setSearchInput("");
            setFilters({});
            if (page !== "1") setPage("1");
          }}
        >
          {t("Reset")}
        </Button>
      </div>

      <CardList<Workflow>
        title={t("Workflows")}
        description={t("Automate work across your workspace")}
        paginateUrl={`/${props.workspaceId}/workflows/all`}
        queryKeys={[queryKeys.workflows]}
        queryParams={{
          search: filters.search,
          enabled: filters.enabled,
          trigger_type: filters.triggerType,
        }}
        workspaceId={props.workspaceId}
        emptyState={
          <EmptyState
            title={t("No workflows yet")}
            description={t(
              "Create one from scratch or start from a ready-made template.",
            )}
            action={
              <div className="flex flex-wrap items-center justify-center gap-2">
                {canCreate ? (
                  <Button
                    onClick={() => {
                      setEditing(null);
                      setBuilderOpen(true);
                    }}
                    LeftIcon={<PlusIcon className="h-5 w-5" />}
                  >
                    {t("New workflow")}
                  </Button>
                ) : null}
                {canCreate ? (
                  <Button
                    variant="simple"
                    onClick={() => setTemplatesOpen(true)}
                    LeftIcon={<Squares2X2Icon className="h-5 w-5" />}
                  >
                    {t("Browse templates")}
                  </Button>
                ) : null}
              </div>
            }
          />
        }
        otherActions={
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="small"
              variant="simple"
              onClick={() => {
                setHistoryWorkflowId(undefined);
                setHistoryOpen(true);
              }}
              LeftIcon={<ClockIcon className="h-4 w-4" />}
            >
              {t("Run history")}
            </Button>
            <Button
              size="small"
              variant="simple"
              onClick={() => setAnalyticsOpen(true)}
              LeftIcon={<ChartBarIcon className="h-4 w-4" />}
            >
              {t("Analytics")}
            </Button>
            {canCreate ? (
              <Button
                size="small"
                variant="simple"
                onClick={() => setTemplatesOpen(true)}
                LeftIcon={<Squares2X2Icon className="h-4 w-4" />}
              >
                {t("Templates")}
              </Button>
            ) : null}
            {canCreate ? (
              <Button
                size="small"
                onClick={() => {
                  setEditing(null);
                  setBuilderOpen(true);
                }}
                LeftIcon={<PlusIcon className="h-4 w-4" />}
              >
                {t("New workflow")}
              </Button>
            ) : null}
          </div>
        }
        cardRenderer={(workflow) => (
          <WorkflowCard
            workflow={workflow}
            formTitles={formTitles}
            canUpdate={canUpdate}
            canDelete={canDelete}
            onEdit={() => {
              setEditing(workflow);
              setBuilderOpen(true);
            }}
            onRun={() => runWorkflow(workflow.id)}
            running={running && runningWorkflowId === workflow.id}
            onToggle={(enabled) => toggleWorkflow({ workflow, enabled })}
            toggling={toggling && togglingWorkflow?.workflow.id === workflow.id}
            onHistory={() => {
              setHistoryWorkflowId(workflow.id);
              setHistoryOpen(true);
            }}
            onDelete={() => deleteWorkflow(workflow.id)}
          />
        )}
      />
    </>
  );
}

function WorkflowCard(props: {
  workflow: Workflow;
  formTitles: Record<string, string>;
  canUpdate: boolean;
  canDelete: boolean;
  onEdit: () => void;
  onRun: () => void;
  running: boolean;
  onToggle: (enabled: boolean) => void;
  toggling: boolean;
  onHistory: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const formatDateTime = useFormatDateTime();
  const workflow = props.workflow;
  const triggerDetail = triggerSummary(
    t,
    workflow.trigger_type,
    workflow.trigger_config,
    props.formTitles[String(workflow.trigger_config?.form_id ?? "")],
  );

  return (
    <div className="relative h-min select-none rounded-lg p-2.5 shadow-sm ring-1 ring-gray-100 hover:ring-primary">
      <div className="mb-1 flex flex-wrap items-center gap-2 pr-20">
        <BoltIcon className="h-4 w-4 text-primary" />
        <span className="font-semibold">{workflow.name}</span>
        {props.canUpdate ? (
          <label className="flex items-center gap-1 text-xs">
            <input
              type="checkbox"
              checked={workflow.enabled}
              disabled={props.toggling}
              onChange={(e) => props.onToggle(e.target.checked)}
              className="h-3.5 w-3.5"
            />
            <span
              className={workflow.enabled ? "text-success" : "text-disabled"}
            >
              {workflow.enabled ? t("Enabled") : t("Disabled")}
            </span>
          </label>
        ) : (
          <span
            className={
              workflow.enabled
                ? "text-xs text-success"
                : "text-xs text-disabled"
            }
          >
            {workflow.enabled ? t("Enabled") : t("Disabled")}
          </span>
        )}
      </div>
      <div
        className="mb-2 truncate text-xs text-disabled"
        title={`${triggerDetail} · ${t("{{count}} actions", { count: (workflow.actions ?? []).length })}`}
      >
        {triggerDetail} ·{" "}
        {t("{{count}} actions", { count: (workflow.actions ?? []).length })}
      </div>
      {workflow.description ? (
        <div className="text-sm">{workflow.description}</div>
      ) : null}
      <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-disabled">
        <span>{`${t("Runs")}: ${workflow.run_count}`}</span>
        {workflow.last_run_at ? (
          <span>{`${t("Last run")}: ${formatDateTime(workflow.last_run_at)}`}</span>
        ) : null}
        {workflow.last_run_status ? (
          <button
            type="button"
            onClick={props.onHistory}
            className={
              workflow.last_run_status === "failed"
                ? "rounded bg-danger/10 px-2 py-0.5 font-medium text-danger"
                : "rounded bg-secondary/10 px-2 py-0.5 font-medium"
            }
          >
            {`${t("Last run")}: ${runStatusLabel(t, workflow.last_run_status)}`}
          </button>
        ) : null}
      </div>
      {workflow.last_run_status === "failed" && workflow.last_run_error ? (
        <div
          className="mt-1 truncate text-xs text-danger"
          title={workflow.last_run_error}
        >
          {workflow.last_run_error}
        </div>
      ) : null}

      <CardActions
        actions={[
          ...(props.canUpdate
            ? [
                {
                  label: t("Edit workflow"),
                  icon: <PencilSquareIcon className="h-8 w-8 p-1.5" />,
                  onClick: props.onEdit,
                },
              ]
            : []),
          ...(props.canDelete
            ? [
                {
                  label: t("Delete workflow"),
                  icon: <TrashIcon className="h-8 w-8 p-1.5" />,
                  danger: true,
                  onClick: props.onDelete,
                  confirm: {
                    title: t("Are you sure?"),
                    description: t(
                      "Are you sure you want to delete this workflow? Its run history is kept.",
                    ),
                  },
                },
              ]
            : []),
        ]}
      />

      <div className="mt-3 flex flex-wrap gap-2">
        {props.canUpdate ? (
          <Button
            size="small"
            variant="simple"
            disabled={props.running}
            onClick={props.onRun}
            LeftIcon={<PlayIcon className="h-4 w-4" />}
          >
            {t("Run now")}
          </Button>
        ) : null}
        <Button
          size="small"
          variant="simple"
          onClick={props.onHistory}
          LeftIcon={<ClockIcon className="h-4 w-4" />}
        >
          {t("History")}
        </Button>
      </div>
    </div>
  );
}
