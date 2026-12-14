"use client";

import { ActionListEditor } from "./actionEditor";
import { ConditionSetEditor } from "./conditionEditor";
import { GraphEditor } from "./graphEditor";
import { DefinitionDiff } from "./versionDiff";
import {
  actionLabel,
  actionSummary,
  nextScheduleRun,
  operatorOptions,
  payloadRows,
  samplePayload,
  triggerConfigFields,
  triggerEventOptions,
  triggerOptions,
  weekdayOptions,
} from "./meta";
import { apiClient } from "@/api/config";
import { queryKeys } from "@/api/queryKeys";
import {
  useCreateWorkflowMutation,
  useGetWorkflow,
  useGetWorkflowRuns,
  useGetWorkflowTemplates,
  useGetWorkflowVersions,
  usePublishWorkflowMutation,
  useRollbackWorkflowVersionMutation,
  useSaveWorkflowDraftMutation,
  useTestWorkflowMutation,
  useUpdateWorkflowMutation,
  WorkflowDefinitionBody,
} from "@/api/workflows/client";
import { Button } from "@/components/lib/button";
import { Input } from "@/components/lib/input";
import { PageLoader } from "@/components/lib/loaders";
import { Modal } from "@/components/lib/modal";
import { ModalFooter } from "@/components/lib/modalFooter";
import { PageNotFound } from "@/components/lib/notFound";
import { SingleSelectInput } from "@/components/lib/singleSelectInput";
import { TextAreaInput } from "@/components/lib/textAreaInput";
import {
  ApiResponse,
  Form,
  PaginationResponse,
  WorkflowAction,
  WorkflowConditionSet,
  WorkflowGraph,
  WorkflowTestResult,
  WorkflowTriggerType,
} from "@/utils/types";
import PlusIcon from "@heroicons/react/24/outline/PlusIcon";
import ArrowLeftIcon from "@heroicons/react/24/outline/ArrowLeftIcon";
import TrashIcon from "@heroicons/react/24/outline/TrashIcon";
import { useFormatDateTime } from "@/hooks/dateLocale";
import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { FormEvent, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

type BuilderState = {
  name: string;
  description: string;
  enabled: boolean;
  triggerType: WorkflowTriggerType;
  triggerConfig: Record<string, unknown>;
  conditions: WorkflowConditionSet;
  actions: WorkflowAction[];
  graph: WorkflowGraph;
};

const emptyState: BuilderState = {
  name: "",
  description: "",
  enabled: true,
  // nothing fires until the user picks a real trigger
  triggerType: "manual",
  triggerConfig: {},
  conditions: { match: "all", groups: [] },
  actions: [],
  graph: { nodes: [], edges: [] },
};

// Mirrors the server rules so the builder can mark the offending field before
// submitting. Error values are translation keys keyed by a dotted path.
function collectBuilderErrors(form: BuilderState): Record<string, string> {
  const errors: Record<string, string> = {};
  if (!form.name.trim()) errors.name = "Name is required";
  if (form.actions.length === 0 && !graphHasNodes(form.graph)) errors.actions = "Add at least one action";
  if (form.actions.length > 0 && graphHasNodes(form.graph)) errors.actions = "Use either the action list or the graph, not both";
  if (
    form.triggerType === "form_response" &&
    form.triggerConfig.form_id === undefined
  ) {
    errors.trigger = "Choose a form, or explicitly choose Any form";
  }
  if (form.triggerType === "schedule") {
    const mode = String(form.triggerConfig.mode ?? "interval");
    if (mode === "daily" || mode === "weekly") {
      if (
        !/^([01]\d|2[0-3]):[0-5]\d$/.test(
          String(form.triggerConfig.time ?? "09:00"),
        )
      )
        errors.trigger = "Time must be HH:MM";
      const timezone = String(form.triggerConfig.timezone ?? "");
      if (timezone && !isValidTimeZone(timezone))
        errors.trigger = "Unknown timezone";
      if (mode === "weekly") {
        const weekday = Number(form.triggerConfig.weekday ?? 1);
        if (weekday < 1 || weekday > 7) errors.trigger = "Pick a weekday";
      }
    }
  }
  validateConditionSet(form.conditions, "conditions", errors);
  form.actions.forEach((action, index) =>
    validateActionFields(action, `actions.${index}`, errors),
  );
  return errors;
}

function isValidTimeZone(timeZone: string) {
  try {
    new Intl.DateTimeFormat(undefined, { timeZone });
    return true;
  } catch {
    return false;
  }
}

function validateConditionSet(
  set: WorkflowConditionSet | undefined,
  prefix: string,
  errors: Record<string, string>,
) {
  (set?.groups ?? []).forEach((group, groupIndex) => {
    (group.conditions ?? []).forEach((condition, conditionIndex) => {
      if (!condition.field.trim())
        errors[`${prefix}.${groupIndex}.${conditionIndex}`] =
          "Field is required";
    });
  });
}

function validateActionFields(
  action: WorkflowAction,
  prefix: string,
  errors: Record<string, string>,
) {
  switch (action.type) {
    case "webhook": {
      const url = String(action.config.url ?? "");
      if (!url.startsWith("http://") && !url.startsWith("https://"))
        errors[prefix] = "Webhook URL must start with http:// or https://";
      break;
    }
    case "delay":
      if (Number(action.config.minutes ?? 0) <= 0)
        errors[prefix] = "Wait needs at least one minute";
      break;
    case "create_task":
      if (!String(action.config.title ?? "").trim())
        errors[prefix] = "Task title is required";
      break;
    case "create_event": {
      if (!String(action.config.start_time ?? "").trim())
        errors[prefix] = "Start time is required";
      const timezone = String(action.config.timezone ?? "");
      if (timezone && !isValidTimeZone(timezone))
        errors[prefix] = "Unknown timezone";
      break;
    }
    case "branch": {
      const condition = action.config.condition as
        WorkflowConditionSet | undefined;
      validateConditionSet(
        { match: condition?.match ?? "all", groups: condition?.groups ?? [] },
        `${prefix}.condition`,
        errors,
      );
      ([action.config.then, action.config.else] as unknown[]).forEach(
        (list, side) => {
          if (!Array.isArray(list)) return;
          (list as WorkflowAction[]).forEach((nested, index) =>
            validateActionFields(
              nested,
              `${prefix}.${side === 0 ? "then" : "else"}.${index}`,
              errors,
            ),
          );
        },
      );
      break;
    }
  }
}

export function WorkflowEditor(props: {
  workspaceId: string;
  workflowId?: string;
  templateId?: string;
}) {
  const { t } = useTranslation();
  const router = useRouter();
  const formatDateTime = useFormatDateTime();
  const listUrl = `/app/${props.workspaceId}/workflows`;
  const [payloadRunId, setPayloadRunId] = useState("");
  const [form, setForm] = useState<BuilderState>(emptyState);
  const [initialForm, setInitialForm] = useState(() =>
    JSON.stringify(emptyState),
  );
  const [ready, setReady] = useState(false);
  // per-trigger config kept aside while another trigger type is active
  const [triggerConfigs, setTriggerConfigs] = useState<
    Record<string, Record<string, unknown>>
  >({});
  const [discardOpen, setDiscardOpen] = useState(false);
  // validation is only surfaced after a save attempt, not on an untouched form
  const [submitAttempted, setSubmitAttempted] = useState(false);
  const [sample, setSample] = useState<Array<{ key: string; value: string }>>(
    [],
  );
  const [testResult, setTestResult] = useState<WorkflowTestResult | null>(null);
  const {
    data: workflowRes,
    isPending: workflowPending,
    isError: workflowError,
  } = useGetWorkflow(props.workspaceId, props.workflowId);
  const workflow = workflowRes?.data ?? null;
  const { data: templatesRes, isPending: templatesPending } =
    useGetWorkflowTemplates(
      props.workspaceId,
      !!props.templateId && !props.workflowId,
    );
  const template = props.templateId
    ? (templatesRes?.data?.find((item) => item.id === props.templateId) ?? null)
    : null;
  const { data: forms } = useQuery({
    queryKey: [queryKeys.forms, props.workspaceId, "picker"],
    queryFn: () =>
      apiClient<ApiResponse<PaginationResponse<Form>>>(
        `/${props.workspaceId}/forms/all?page=1&limit=100`,
      ),
  });

  useEffect(() => {
    if (ready) return;
    // wait for the record (or the template) the page was opened for
    if (props.workflowId && !workflow) return;
    if (!props.workflowId && props.templateId && templatesPending) return;
    const wf = workflow;
    // an unpublished draft wins over the live definition
    const draft = wf?.draft?.trigger_type ? wf.draft : undefined;
    const next = wf
      ? {
          name: wf.name,
          description: wf.description || "",
          enabled: wf.enabled,
          triggerType: (draft?.trigger_type ??
            wf.trigger_type) as WorkflowTriggerType,
          triggerConfig: draft?.trigger_config ?? wf.trigger_config ?? {},
          conditions: {
            match: draft?.conditions?.match || wf.conditions?.match || "all",
            groups: draft?.conditions?.groups ?? wf.conditions?.groups ?? [],
          },
          actions: draft?.actions ?? wf.actions ?? [],
          graph: draft?.graph ?? wf.graph ?? { nodes: [], edges: [] },
        }
      : template
        ? {
            name: template.name,
            description: template.description,
            // a template is a starting point, never a live automation
            enabled: false,
            triggerType: template.trigger_type,
            triggerConfig: template.trigger_config || {},
            conditions: {
              match: template.conditions?.match || "all",
              groups: template.conditions?.groups ?? [],
            },
            actions: template.actions ?? [],
            graph: { nodes: [], edges: [] },
          }
        : emptyState;
    setForm(next);
    setInitialForm(JSON.stringify(next));
    setTriggerConfigs({ [next.triggerType]: next.triggerConfig });
    setDiscardOpen(false);
    setTestResult(null);
    setPayloadRunId("");
    setSample(
      sampleRows(wf?.trigger_type ?? template?.trigger_type ?? "form_response"),
    );
    setReady(true);
  }, [ready, workflow, template, templatesPending, props.workflowId, props.templateId]);

  const isDirty = JSON.stringify(form) !== initialForm;

  // the page has no close event, so only the explicit exits and the tab
  // itself are guarded; browser back still drops the draft
  function requestClose() {
    if (isDirty) {
      setDiscardOpen(true);
      return;
    }
    router.push(listUrl);
  }

  useEffect(() => {
    function onBeforeUnload(e: BeforeUnloadEvent) {
      if (isDirty) e.preventDefault();
    }
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [isDirty]);

  const { mutate: createWorkflow, isPending: creating } =
    useCreateWorkflowMutation(props.workspaceId, {
      onSuccess: () => router.push(listUrl),
    });
  const { mutate: updateWorkflow, isPending: updating } =
    useUpdateWorkflowMutation(props.workspaceId, {
      onSuccess: () => router.push(listUrl),
    });
  const workflowId = props.workflowId ?? "";
  const { mutateAsync: saveDraftAsync, isPending: savingDraft } =
    useSaveWorkflowDraftMutation(props.workspaceId, workflowId);
  const { mutateAsync: publishAsync, isPending: publishing } =
    usePublishWorkflowMutation(props.workspaceId, workflowId);
  const {
    mutate: rollbackVersion,
    isPending: rollingBack,
    variables: rollingBackId,
  } = useRollbackWorkflowVersionMutation(props.workspaceId, workflowId);
  const { data: versionsData } = useGetWorkflowVersions(
    props.workspaceId,
    workflowId,
    ready && !!workflowId,
  );
  const { data: recentRuns } = useGetWorkflowRuns(
    props.workspaceId,
    { workflowId: workflowId || undefined, page: 1, limit: 5 },
    ready && !!workflowId,
  );

  const { mutate: testWorkflow, isPending: testing } = useTestWorkflowMutation(
    props.workspaceId,
    {
      onSuccess: setTestResult,
    },
  );

  function currentDefinition(): WorkflowDefinitionBody {
    return {
      trigger_type: form.triggerType,
      trigger_config: form.triggerConfig,
      conditions: form.conditions,
      actions: graphHasNodes(form.graph) ? [] : form.actions,
      graph: form.graph,
    };
  }

  async function publishCurrent() {
    if (!workflowId) return;
    try {
      await saveDraftAsync(currentDefinition());
      await publishAsync();
    } catch {
      // the mutation toasts the failure
    }
  }

  function set<K extends keyof BuilderState>(key: K, value: BuilderState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
  }

  function setTrigger(trigger: WorkflowTriggerType) {
    setTriggerConfigs((prev) => ({
      ...prev,
      [form.triggerType]: form.triggerConfig,
    }));
    setForm((prev) => ({
      ...prev,
      triggerType: trigger,
      triggerConfig: triggerConfigs[trigger] ?? {},
    }));
    setSample(sampleRows(trigger));
    setTestResult(null);
  }

  function setScheduleMode(mode: string) {
    setTriggerConfig("mode", mode);
    if (mode !== "interval" && form.triggerConfig.timezone === undefined) {
      setTriggerConfig(
        "timezone",
        Intl.DateTimeFormat().resolvedOptions().timeZone,
      );
    }
  }

  function setTriggerConfig(key: string, value: unknown) {
    setForm((prev) => {
      const next = { ...prev.triggerConfig };
      if (value === undefined) delete next[key];
      else next[key] = value;
      return { ...prev, triggerConfig: next };
    });
  }

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (Object.keys(collectBuilderErrors(form)).length > 0) {
      setSubmitAttempted(true);
      toast.error(t("Fix the highlighted fields before saving."));
      return;
    }
    const body = {
      name: form.name.trim(),
      description: form.description,
      enabled: form.enabled,
      trigger_type: form.triggerType,
      trigger_config: form.triggerConfig,
      conditions: form.conditions,
      actions: graphHasNodes(form.graph) ? [] : form.actions,
      graph: form.graph,
    };
    if (workflowId) updateWorkflow({ ...body, id: workflowId });
    else createWorkflow(body);
  }

  function runTest() {
    testWorkflow({
      triggerType: form.triggerType,
      triggerConfig: form.triggerConfig,
      conditions: form.conditions,
      actions: form.actions,
      triggerPayload: pairsToPayload(sample),
    });
  }

  const errors = collectBuilderErrors(form);
  const scheduleMode = String(form.triggerConfig.mode ?? "interval");
  const scheduleTimeZone = String(form.triggerConfig.timezone || "UTC");
  const nextRun = nextScheduleRun(form.triggerConfig);

  const formOptions = [
    { value: "", label: t("Select a form") },
    { value: "any", label: t("Any form") },
    ...((forms?.data?.docs ?? []).map((item) => ({
      value: item.id,
      label: item.title,
    })) as Array<{ value: string; label: string }>),
  ];

  if (props.workflowId) {
    if (workflowError) return <PageNotFound />;
    if (workflowPending || !ready) return <PageLoader />;
  } else if (!ready) {
    return <PageLoader />;
  }

  return (
    <>
      <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="simple"
            size="small"
            onClick={() => requestClose()}
            LeftIcon={<ArrowLeftIcon className="h-4 w-4" />}
          >
            {t("Back")}
          </Button>
          <h1 className="text-xl font-semibold leading-6 text-gray-900">
            {workflowId ? t("Edit workflow") : t("New workflow")}
          </h1>
        </div>
        <form className="flex flex-col gap-5" onSubmit={handleSubmit}>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Input
              name="name"
              label={t("Name")}
              required
              value={form.name}
              errorText={submitAttempted && errors.name ? t(errors.name) : undefined}
              onChange={(e) => set("name", e.target.value)}
            />
            <div className="flex items-center gap-3 pt-6">
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={form.enabled}
                  onChange={(e) => set("enabled", e.target.checked)}
                  className="h-4 w-4"
                />
                {t("Enabled")}
              </label>
            </div>
            <div className="sm:col-span-2">
              <TextAreaInput
                name="description"
                label={t("Description")}
                rows={2}
                value={form.description}
                onChange={(e) => set("description", e.target.value)}
              />
            </div>
          </div>

          <section className="flex flex-col gap-3">
            <h3 className="text-base font-semibold">{t("Trigger")}</h3>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <SingleSelectInput
                name="trigger"
                label={t("Starts when")}
                value={form.triggerType}
                options={triggerOptions(t)}
                onChange={(value) => setTrigger(value as WorkflowTriggerType)}
              />
              {form.triggerType === "form_response" ? (
                <SingleSelectInput
                  name="form_id"
                  label={t("Form")}
                  value={
                    form.triggerConfig.form_id === undefined
                      ? ""
                      : form.triggerConfig.form_id === ""
                        ? "any"
                        : String(form.triggerConfig.form_id)
                  }
                  options={formOptions}
                  onChange={(value) =>
                    setTriggerConfig(
                      "form_id",
                      value === "any" ? "" : value === "" ? undefined : value,
                    )
                  }
                />
              ) : null}
              {form.triggerType === "form_response" ? (
                <SingleSelectInput
                  name="form-event"
                  label={t("Activity")}
                  value={String(form.triggerConfig.event ?? "any")}
                  options={triggerEventOptions(t).filter(
                    (option) => option.value !== "status_changed",
                  )}
                  onChange={(value) => setTriggerConfig("event", value)}
                />
              ) : null}
              {form.triggerType === "task" ? (
                <SingleSelectInput
                  name="task-event"
                  label={t("Activity")}
                  value={String(form.triggerConfig.event ?? "any")}
                  options={triggerEventOptions(t)}
                  onChange={(value) => setTriggerConfig("event", value)}
                />
              ) : null}
              {form.triggerType === "calendar_event" ? (
                <SingleSelectInput
                  name="calendar-event"
                  label={t("Activity")}
                  value={String(form.triggerConfig.event ?? "any")}
                  options={triggerEventOptions(t).filter(
                    (option) => option.value !== "status_changed",
                  )}
                  onChange={(value) => setTriggerConfig("event", value)}
                />
              ) : null}
              {form.triggerType === "schedule" ? (
                <>
                  <SingleSelectInput
                    name="schedule-mode"
                    label={t("Repeat")}
                    value={scheduleMode}
                    options={[
                      { value: "interval", label: t("Every N minutes") },
                      { value: "daily", label: t("Daily") },
                      { value: "weekly", label: t("Weekly") },
                    ]}
                    onChange={setScheduleMode}
                  />
                  {scheduleMode === "interval" ? (
                    <Input
                      name="interval_minutes"
                      type="number"
                      min={5}
                      label={t("Every N minutes")}
                      value={String(form.triggerConfig.interval_minutes ?? 60)}
                      onChange={(e) =>
                        setTriggerConfig(
                          "interval_minutes",
                          Number(e.target.value),
                        )
                      }
                    />
                  ) : (
                    <>
                      <Input
                        name="schedule-time"
                        type="time"
                        label={t("At")}
                        value={String(form.triggerConfig.time ?? "09:00")}
                        onChange={(e) =>
                          setTriggerConfig("time", e.target.value)
                        }
                      />
                      {scheduleMode === "weekly" ? (
                        <SingleSelectInput
                          name="schedule-weekday"
                          label={t("On")}
                          value={String(form.triggerConfig.weekday ?? 1)}
                          options={weekdayOptions(t)}
                          onChange={(value) =>
                            setTriggerConfig("weekday", Number(value))
                          }
                        />
                      ) : null}
                      <Input
                        name="schedule-timezone"
                        label={t("Timezone")}
                        placeholder="Asia/Kolkata"
                        value={String(form.triggerConfig.timezone ?? "")}
                        onChange={(e) =>
                          setTriggerConfig("timezone", e.target.value)
                        }
                      />
                    </>
                  )}
                  {nextRun ? (
                    <p className="text-xs text-disabled sm:col-span-2">
                      {t("Next run: {{when}}", {
                        when: new Intl.DateTimeFormat(undefined, {
                          dateStyle: "medium",
                          timeStyle: "short",
                          timeZone: scheduleTimeZone,
                        }).format(nextRun),
                      })}
                    </p>
                  ) : null}
                </>
              ) : null}
              {submitAttempted && errors.trigger ? (
                <p className="text-sm text-danger sm:col-span-2">
                  {t(errors.trigger)}
                </p>
              ) : null}
            </div>
          </section>

          <section className="flex flex-col gap-3">
            <div>
              <h3 className="text-base font-semibold">{t("Conditions")}</h3>
              <p className="text-sm text-disabled">
                {t("Leave empty to always run.")}
              </p>
            </div>
            <ConditionSetEditor
              value={form.conditions}
              onChange={(value) => set("conditions", value)}
              fieldSuggestions={triggerConfigFields[form.triggerType]}
              errors={submitAttempted ? errors : {}}
              pathPrefix="conditions"
            />
          </section>

          <section className="flex flex-col gap-3">
            <div>
              <h3 className="text-base font-semibold">{t("Actions")}</h3>
              <p className="text-sm text-disabled">
                {t("Actions run in order.")}
              </p>
            </div>
            <ActionListEditor
              actions={form.actions}
              onChange={(actions) => set("actions", actions)}
              workspaceId={props.workspaceId}
              fieldSuggestions={triggerConfigFields[form.triggerType]}
              errors={submitAttempted ? errors : {}}
              pathPrefix="actions"
            />
          </section>

          <section className="flex flex-col gap-3">
            <div>
              <h3 className="text-base font-semibold">
                {t("Graph (advanced)")}
              </h3>
              <p className="text-sm text-disabled">
                {t(
                  "Nodes and edges as JSON. When the graph has nodes, the action list above is ignored.",
                )}
              </p>
            </div>
            <GraphEditor
              value={form.graph}
              onChange={(graph) => set("graph", graph)}
              workspaceId={props.workspaceId}
              fieldSuggestions={triggerConfigFields[form.triggerType]}
            />
            <details>
              <summary className="cursor-pointer text-xs text-disabled">
                {t("View graph JSON")}
              </summary>
              <pre className="mt-1 max-h-40 overflow-auto text-xs text-disabled">
                {JSON.stringify(form.graph, null, 2)}
              </pre>
            </details>
          </section>

          {workflowId ? (
            <section className="flex flex-col gap-2">
              <h3 className="text-base font-semibold">{t("Versions")}</h3>
              {(versionsData?.data ?? []).length === 0 ? (
                <p className="text-sm text-disabled">
                  {t("No published versions yet.")}
                </p>
              ) : (
                <div className="flex flex-col gap-2">
                  {(versionsData?.data ?? []).map((version) => (
                    <div
                      key={version.id}
                      className="border-cardBorder rounded-md border p-2 text-sm"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs text-disabled">
                          {new Date(version.created_at).toLocaleString()}
                        </span>
                        <Button
                          type="button"
                          variant="simple"
                          size="small"
                          disabled={rollingBack && rollingBackId === version.id}
                          onClick={() => rollbackVersion(version.id)}
                        >
                          {t("Roll back")}
                        </Button>
                      </div>
                      <details className="mt-1">
                        <summary className="cursor-pointer text-xs text-disabled">
                          {t("Compare with current")}
                        </summary>
                        <DefinitionDiff
                          before={version.definition}
                          after={currentDefinition()}
                        />
                      </details>
                    </div>
                  ))}
                </div>
              )}
            </section>
          ) : null}

          <section className="border-cardBorder flex flex-col gap-3 rounded-md border p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="text-base font-semibold">{t("Test run")}</h3>
                <p className="text-sm text-disabled">
                  {t("Try the draft with sample data. Nothing is executed.")}
                </p>
              </div>
              <Button
                type="button"
                variant="simple"
                size="small"
                onClick={runTest}
                disabled={testing}
              >
                {t("Run test")}
              </Button>
            </div>

            {workflowId && (recentRuns?.data?.docs ?? []).length > 0 ? (
              <div className="flex flex-wrap items-end gap-2">
                <SingleSelectInput
                  name="payload-run"
                  label={t("Use a real payload from")}
                  value={payloadRunId}
                  options={[
                    { value: "", label: t("Choose a run") },
                    ...(recentRuns?.data?.docs ?? []).map((run) => ({
                      value: run.id,
                      label: `${formatDateTime(run.created_at)} · ${run.status}`,
                    })),
                  ]}
                  onChange={setPayloadRunId}
                />
                <Button
                  type="button"
                  variant="simple"
                  size="small"
                  disabled={!payloadRunId}
                  onClick={() => {
                    const run = recentRuns?.data?.docs.find(
                      (item) => item.id === payloadRunId,
                    );
                    if (run) setSample(payloadRows(run.trigger_payload));
                  }}
                >
                  {t("Load payload")}
                </Button>
              </div>
            ) : null}

            <div className="flex flex-col gap-2">
              {sample.map((pair, index) => (
                <div
                  key={index}
                  className="grid grid-cols-1 items-end gap-2 sm:grid-cols-[1fr_1fr_auto]"
                >
                  <Input
                    label={t("Field")}
                    value={pair.key}
                    onChange={(e) =>
                      setSample((prev) =>
                        prev.map((item, i) =>
                          i === index ? { ...item, key: e.target.value } : item,
                        ),
                      )
                    }
                  />
                  <Input
                    label={t("Value")}
                    value={pair.value}
                    onChange={(e) =>
                      setSample((prev) =>
                        prev.map((item, i) =>
                          i === index
                            ? { ...item, value: e.target.value }
                            : item,
                        ),
                      )
                    }
                  />
                  <Button
                    type="button"
                    variant="simple"
                    size="small"
                    onClick={() =>
                      setSample((prev) => prev.filter((_, i) => i !== index))
                    }
                    LeftIcon={<TrashIcon className="h-4 w-4" />}
                  >
                    {t("Remove")}
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="simple"
                size="small"
                onClick={() =>
                  setSample((prev) => [...prev, { key: "", value: "" }])
                }
                LeftIcon={<PlusIcon className="h-4 w-4" />}
              >
                {t("Add sample field")}
              </Button>
            </div>

            {testResult ? (
              <div className="flex flex-col gap-2 text-sm">
                <div
                  className={
                    testResult.conditions_matched
                      ? "text-success"
                      : "text-danger"
                  }
                >
                  {testResult.conditions_matched
                    ? t("Conditions matched")
                    : t("Conditions did not match")}
                </div>
                {!testResult.conditions_matched &&
                (testResult.failed_conditions ?? []).length > 0 ? (
                  <ul className="list-disc ps-5 text-xs text-danger">
                    {(testResult.failed_conditions ?? []).map(
                      (check, index) => (
                        <li key={index}>
                          {check.field}{" "}
                          {operatorOptions(t).find(
                            (option) => option.value === check.operator,
                          )?.label ?? check.operator}{" "}
                          {JSON.stringify(check.expected ?? null)} →{" "}
                          {check.exists
                            ? JSON.stringify(check.actual ?? null)
                            : "∅"}
                        </li>
                      ),
                    )}
                  </ul>
                ) : null}
                {testResult.actions.map((action, index) => {
                  const summary = actionSummary(action);
                  return (
                    <div key={index} className="rounded bg-secondary/10 p-2">
                      <div className="font-medium">
                        {index + 1}. {actionLabel(t, action.type)}
                      </div>
                      {summary ? (
                        <div className="mt-1 text-xs">{summary}</div>
                      ) : null}
                      {action.config ? (
                        <details className="mt-1">
                          <summary className="cursor-pointer text-xs text-disabled">
                            {t("Raw config")}
                          </summary>
                          <pre className="mt-1 overflow-x-auto text-xs text-disabled">
                            {JSON.stringify(action.config, null, 2)}
                          </pre>
                        </details>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            ) : null}
          </section>

          <ModalFooter className="sticky bottom-0 z-10 flex-col items-stretch gap-2 border-t border-borderColor bg-white py-3 sm:flex-row sm:items-center">
            {submitAttempted && Object.keys(errors).length > 0 ? (
              <p className="mr-auto text-xs text-danger">
                {t("Fix the highlighted fields before saving.")}
              </p>
            ) : null}
            <Button
              type="button"
              variant="simple"
              size="small"
              className="sm:ml-auto"
              onClick={() => requestClose()}
            >
              {t("Cancel")}
            </Button>
            {workflowId ? (
              <>
                <Button
                  type="button"
                  variant="simple"
                  size="small"
                  disabled={savingDraft || publishing}
                  onClick={() => saveDraftAsync(currentDefinition())}
                >
                  {t("Save draft")}
                </Button>
                <Button
                  type="button"
                  variant="simple"
                  size="small"
                  disabled={savingDraft || publishing}
                  onClick={publishCurrent}
                >
                  {t("Publish")}
                </Button>
              </>
            ) : null}
            <Button
              type="submit"
              size="small"
              disabled={creating || updating || Object.keys(errors).length > 0}
            >
              {workflowId ? t("Update") : t("Create")}
            </Button>
          </ModalFooter>
        </form>
      </div>

      <Modal
        open={discardOpen}
        setOpen={setDiscardOpen}
        title={t("Discard this workflow?")}
        className="max-w-md"
      >
        <div className="p-4">
          <p>{t("Your unsaved changes will be lost.")}</p>
          <ModalFooter className="mt-6">
            <Button
              type="button"
              variant="simple"
              size="small"
              onClick={() => setDiscardOpen(false)}
            >
              {t("Keep editing")}
            </Button>
            <Button
              type="button"
              variant="danger"
              size="small"
              onClick={() => {
                setDiscardOpen(false);
                router.push(listUrl);
              }}
            >
              {t("Discard")}
            </Button>
          </ModalFooter>
        </div>
      </Modal>
    </>
  );
}

function sampleRows(trigger: WorkflowTriggerType) {
  return Object.entries(samplePayload(trigger)).map(([key, value]) => ({
    key,
    value,
  }));
}

// pairsToPayload turns dotted field paths back into the nested object shape the
// trigger payload has, so "response.name" matches what the engine looks up.
export function pairsToPayload(
  pairs: Array<{ key: string; value: string }>,
): Record<string, unknown> {
  const payload: Record<string, unknown> = {};
  for (const pair of pairs) {
    const path = pair.key.trim();
    if (!path) continue;
    let value: unknown = pair.value;
    try {
      value = JSON.parse(pair.value);
    } catch {
      value = pair.value;
    }
    const parts = path.split(".");
    let cursor = payload;
    parts.forEach((part, index) => {
      if (index === parts.length - 1) {
        cursor[part] = value;
        return;
      }
      if (typeof cursor[part] !== "object" || cursor[part] === null)
        cursor[part] = {};
      cursor = cursor[part] as Record<string, unknown>;
    });
  }
  return payload;
}

function graphHasNodes(graph: WorkflowGraph | undefined) {
  return (graph?.nodes ?? []).length > 0;
}
