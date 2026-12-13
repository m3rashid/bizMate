"use client";

import { actionLabel, triggerLabel } from "./meta";
import {
  useCancelWorkflowRunMutation,
  useGetWorkflowRunNodes,
  useGetWorkflowRuns,
  useGetWorkflows,
  useRetryWorkflowNodeMutation,
  useRetryWorkflowRunMutation,
} from "@/api/workflows/client";
import { Button } from "@/components/lib/button";
import { Drawer } from "@/components/lib/drawer";
import { PageLoader } from "@/components/lib/loaders";
import { Pagination } from "@/components/lib/pagination";
import { SingleSelectInput } from "@/components/lib/singleSelectInput";
import { useFormatDateTime } from "@/hooks/dateLocale";
import { cn } from "@/utils/helpers";
import { WorkflowRun } from "@/utils/types";
import ArrowPathIcon from "@heroicons/react/24/outline/ArrowPathIcon";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

export function WorkflowRunHistory(props: {
  open: boolean;
  setOpen: (open: boolean) => void;
  workspaceId: string;
  workflowId?: string;
}) {
  const { t } = useTranslation();
  const formatDateTime = useFormatDateTime();
  const [page, setPage] = useState(1);
  const [status, setStatus] = useState("");
  const [workflowFilter, setWorkflowFilter] = useState(props.workflowId ?? "");
  const [expanded, setExpanded] = useState<string | null>(null);

  // reopening from a card starts filtered to that workflow; the filter then
  // survives paging and status changes until the drawer is reopened
  useEffect(() => {
    if (!props.open) return;
    setWorkflowFilter(props.workflowId ?? "");
    setPage(1);
  }, [props.open, props.workflowId]);

  const { data: workflows } = useGetWorkflows(props.workspaceId, {
    page: 1,
    limit: 50,
  });
  const { data, isPending } = useGetWorkflowRuns(props.workspaceId, {
    workflowId: workflowFilter || undefined,
    status: status || undefined,
    page,
    limit: 20,
  });
  const { mutate: retryRun, isPending: retrying } = useRetryWorkflowRunMutation(
    props.workspaceId,
  );
  const { mutate: cancelRun, isPending: canceling } =
    useCancelWorkflowRunMutation(props.workspaceId);

  const result = data?.data;
  const workflowOptions = [
    { value: "", label: t("All workflows") },
    ...(workflows?.data?.docs ?? []).map((workflow) => ({
      value: workflow.id,
      label: workflow.name,
    })),
  ];

  return (
    <Drawer
      open={props.open}
      setOpen={props.setOpen}
      from="right"
      title={t("Run history")}
      className="w-full max-w-2xl"
    >
      <div className="flex h-full flex-col gap-4 p-4">
        <SingleSelectInput
          name="workflow"
          label={t("Workflow")}
          value={workflowFilter}
          options={workflowOptions}
          onChange={(value) => {
            setWorkflowFilter(value);
            setPage(1);
          }}
        />
        <SingleSelectInput
          name="status"
          label={t("Status")}
          value={status}
          options={[
            { value: "", label: t("All") },
            { value: "success", label: t("Success") },
            { value: "failed", label: t("Failed") },
            { value: "waiting", label: t("Waiting") },
            { value: "running", label: t("Running") },
            { value: "skipped", label: t("Skipped") },
            { value: "canceled", label: t("Canceled") },
          ]}
          onChange={(value) => {
            setStatus(value);
            setPage(1);
          }}
        />

        {isPending ? (
          <PageLoader />
        ) : (
          <div className="flex flex-1 flex-col gap-2 overflow-y-auto">
            {(result?.docs ?? []).length === 0 ? (
              <p className="text-sm text-disabled">{t("No runs yet.")}</p>
            ) : null}
            {(result?.docs ?? []).map((run) => (
              <RunRow
                key={run.id}
                run={run}
                workspaceId={props.workspaceId}
                open={expanded === run.id}
                onToggle={() =>
                  setExpanded((prev) => (prev === run.id ? null : run.id))
                }
                onRetry={() => retryRun(run.id)}
                onCancel={() => cancelRun(run.id)}
                onWorkflowClick={setWorkflowFilter}
                retrying={retrying}
                canceling={canceling}
                formatDateTime={formatDateTime}
              />
            ))}
          </div>
        )}

        {result ? (
          <Pagination
            page={result.page}
            count={result.count}
            limit={result.limit}
            totalDocs={result.totalDocs}
            hasNextPage={result.hasNextPage}
            hasPreviousPage={result.hasPreviousPage}
            onNextClick={() => setPage((prev) => prev + 1)}
            onPreviousClick={() => setPage((prev) => Math.max(1, prev - 1))}
          />
        ) : null}
      </div>
    </Drawer>
  );
}

function RunRow(props: {
  workspaceId: string;
  run: WorkflowRun;
  open: boolean;
  onToggle: () => void;
  onRetry: () => void;
  onCancel: () => void;
  onWorkflowClick?: (workflowId: string) => void;
  retrying: boolean;
  canceling: boolean;
  formatDateTime: (value: string | Date) => string;
}) {
  const { t } = useTranslation();
  const [confirmRetry, setConfirmRetry] = useState(false);
  const run = props.run;
  const retryable = ["failed", "skipped"].includes(run.status);
  const cancelable =
    ["queued", "running", "waiting"].includes(run.status) &&
    !run.cancel_requested_at;
  const skippedReason =
    run.error ||
    (run.conditions_matched === false
      ? t("Conditions were not met")
      : t("No reason was recorded"));

  return (
    <div className="border-cardBorder rounded-md border p-3">
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <span className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            className="flex items-center gap-2 text-left"
            onClick={props.onToggle}
            aria-expanded={props.open}
          >
            <span
              className={cn(
                "rounded px-2 py-0.5 text-xs font-medium capitalize",
                statusClassName(run.status),
              )}
            >
              {t(capitalize(run.status))}
            </span>
            <span className="text-sm">{triggerLabel(t, run.trigger_type)}</span>
          </button>
          {run.workflow_name ? (
            <button
              type="button"
              className="text-sm font-medium text-primary hover:underline"
              onClick={() => props.onWorkflowClick?.(run.workflow_id)}
            >
              {run.workflow_name}
            </button>
          ) : null}
        </span>
        <span className="text-xs text-disabled">
          {props.formatDateTime(run.created_at)}
        </span>
      </div>

      {props.open ? (
        <div className="mt-3 flex flex-col gap-3 text-sm">
          {run.status === "skipped" ? (
            <div className="text-warning">{skippedReason}</div>
          ) : null}
          {run.error && run.status !== "skipped" ? (
            <div className="text-danger">{run.error}</div>
          ) : null}
          {run.conditions_matched !== null ? (
            <div className="text-xs text-disabled">
              {t("Conditions")}:{" "}
              {run.conditions_matched ? t("Matched") : t("Did not match")}
            </div>
          ) : null}

          {run.source_type && run.source_id ? (
            <div className="text-xs text-disabled">
              {t("Source")}: {run.source_type} ·{" "}
              <span className="font-mono" title={run.source_id}>
                {run.source_id}
              </span>
            </div>
          ) : null}

          {run.cancel_requested_at ? (
            <div className="text-xs text-warning">{t("Cancel requested")}</div>
          ) : null}

          {run.graph_snapshot?.nodes?.length ? (
            <RunNodes workspaceId={props.workspaceId} runId={run.id} />
          ) : null}

          <div>
            <div className="mb-1 font-medium">{t("Trigger data")}</div>
            <pre className="max-h-40 overflow-auto rounded bg-secondary/10 p-2 text-xs">
              {JSON.stringify(run.trigger_payload, null, 2)}
            </pre>
          </div>

          <div>
            <div className="mb-1 font-medium">{t("Actions")}</div>
            {(run.action_log ?? []).length === 0 ? (
              <p className="text-xs text-disabled">{t("No actions ran.")}</p>
            ) : null}
            <div className="flex flex-col gap-2">
              {(run.action_log ?? []).map((entry, index) => (
                <div key={index} className="rounded bg-secondary/10 p-2">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium">
                      {index + 1}. {actionLabel(t, entry.type)}
                    </span>
                    <span
                      className={cn(
                        "text-xs capitalize",
                        entry.status === "failed"
                          ? "text-danger"
                          : entry.status === "waiting"
                            ? "text-warning"
                            : "text-success",
                      )}
                    >
                      {entry.status}
                      {actionDuration(entry.started_at, entry.finished_at) ? (
                        <span className="text-disabled">
                          ·{" "}
                          {actionDuration(entry.started_at, entry.finished_at)}
                        </span>
                      ) : null}
                    </span>
                  </div>
                  {entry.error ? (
                    <div className="mt-1 text-xs text-danger">
                      {entry.error}
                    </div>
                  ) : null}
                  {entry.output ? (
                    <pre className="mt-1 overflow-x-auto text-xs text-disabled">
                      {JSON.stringify(entry.output, null, 2)}
                    </pre>
                  ) : null}
                </div>
              ))}
            </div>
          </div>

          {retryable || cancelable ? (
            <div className="flex flex-wrap gap-2">
              {cancelable ? (
                <Button
                  type="button"
                  variant="simple"
                  size="small"
                  disabled={props.canceling}
                  onClick={props.onCancel}
                >
                  {t("Cancel run")}
                </Button>
              ) : null}
              {retryable ? (
                confirmRetry ? (
                  <div className="bg-warning/10 flex flex-col gap-2 rounded p-2 text-xs">
                    <span>
                      {t(
                        "Retrying runs the actions again and can repeat their side effects.",
                      )}
                    </span>
                    <div className="flex flex-wrap gap-2">
                      <Button
                        type="button"
                        variant="danger"
                        size="small"
                        disabled={props.retrying}
                        onClick={() => {
                          setConfirmRetry(false);
                          props.onRetry();
                        }}
                      >
                        {t("Retry anyway")}
                      </Button>
                      <Button
                        type="button"
                        variant="simple"
                        size="small"
                        onClick={() => setConfirmRetry(false)}
                      >
                        {t("Cancel")}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <Button
                    type="button"
                    variant="simple"
                    size="small"
                    onClick={() => setConfirmRetry(true)}
                    LeftIcon={<ArrowPathIcon className="h-4 w-4" />}
                  >
                    {t("Retry run")}
                  </Button>
                )
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function capitalize(value: string) {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

function statusClassName(status: string) {
  switch (status) {
    case "success":
      return "bg-success/10 text-success";
    case "failed":
      return "bg-danger/10 text-danger";
    case "waiting":
    case "running":
    case "queued":
      return "bg-warning/10 text-warning";
    default:
      return "bg-secondary/10 text-disabled";
  }
}

function RunNodes(props: { workspaceId: string; runId: string }) {
  const { t } = useTranslation();
  const { data, isPending } = useGetWorkflowRunNodes(
    props.workspaceId,
    props.runId,
  );
  const {
    mutate: retryNode,
    isPending: retrying,
    variables: retryingNode,
  } = useRetryWorkflowNodeMutation(props.workspaceId, props.runId);
  const nodes = data?.data ?? [];

  if (isPending)
    return <p className="text-xs text-disabled">{t("Loading...")}</p>;
  if (nodes.length === 0) return null;
  return (
    <div>
      <div className="mb-1 font-medium">{t("Nodes")}</div>
      <div className="flex flex-col gap-2">
        {nodes.map((node) => (
          <div key={node.node_id} className="rounded bg-secondary/10 p-2">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium">{node.node_id}</span>
              <span
                className={cn(
                  "text-xs capitalize",
                  node.status === "failed"
                    ? "text-danger"
                    : node.status === "waiting"
                      ? "text-warning"
                      : node.status === "success"
                        ? "text-success"
                        : "text-disabled",
                )}
              >
                {node.status}
                {actionDuration(node.started_at, node.finished_at) ? (
                  <span className="text-disabled">
                    · {actionDuration(node.started_at, node.finished_at)}
                  </span>
                ) : null}
              </span>
            </div>
            {node.error ? (
              <div className="mt-1 text-xs text-danger">{node.error}</div>
            ) : null}
            {node.output ? (
              <pre className="mt-1 overflow-x-auto text-xs text-disabled">
                {JSON.stringify(node.output, null, 2)}
              </pre>
            ) : null}
            {["failed", "skipped", "canceled"].includes(node.status) ? (
              <Button
                type="button"
                variant="simple"
                size="small"
                className="mt-2"
                disabled={retrying && retryingNode === node.node_id}
                onClick={() => retryNode(node.node_id)}
              >
                {t("Retry node")}
              </Button>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  );
}

function actionDuration(started?: string | null, finished?: string | null) {
  if (!started || !finished) return "";
  const ms = new Date(finished).getTime() - new Date(started).getTime();
  if (!Number.isFinite(ms) || ms < 0) return "";
  return ms < 1000 ? `${ms}ms` : `${(ms / 1000).toFixed(1)}s`;
}
