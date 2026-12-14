"use client";

import { apiClient } from "../config";
import { getQueryClient } from "../provider";
import { setWorkflowEnabled } from "./cache";
import { queryKeys } from "@/api/queryKeys";
import {
  ApiResponse,
  PaginationResponse,
  Workflow,
  WorkflowAnalytics,
  WorkflowDefinition,
  WorkflowGraph,
  WorkflowMeta,
  WorkflowRun,
  WorkflowRunNode,
  WorkflowVersion,
  WorkflowTemplate,
  WorkflowTestResult,
} from "@/utils/types";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export type WorkflowFilters = {
  enabled?: boolean;
  triggerType?: string;
  search?: string;
  page?: number;
  limit?: number;
};

export function workflowFilterParams(filters: WorkflowFilters): string {
  const params = new URLSearchParams();
  if (filters.enabled !== undefined)
    params.set("enabled", String(filters.enabled));
  if (filters.triggerType) params.set("trigger_type", filters.triggerType);
  if (filters.search) params.set("search", filters.search);
  params.set("page", String(filters.page || 1));
  params.set("limit", String(filters.limit || 50));
  return params.toString();
}

export type WorkflowWriteBody = {
  id?: string;
  name: string;
  description?: string;
  enabled: boolean;
  trigger_type: string;
  trigger_config: Record<string, unknown>;
  conditions: Record<string, unknown>;
  actions: Array<{ type: string; config: Record<string, unknown> }>;
  graph?: WorkflowGraph;
};

export type WorkflowRunFilters = {
  workflowId?: string;
  status?: string;
  page?: number;
  limit?: number;
};

export function useGetWorkflows(workspaceId: string, filters: WorkflowFilters) {
  return useQuery({
    queryKey: [queryKeys.workflows, workspaceId, filters],
    queryFn: () =>
      apiClient<ApiResponse<PaginationResponse<Workflow>>>(
        `/${workspaceId}/workflows/all?${workflowFilterParams(filters)}`,
      ),
    staleTime: 0,
    refetchOnMount: "always",
  });
}

export function useGetWorkflow(
  workspaceId: string,
  workflowId?: string | null,
) {
  return useQuery({
    queryKey: [queryKeys.workflow, workspaceId, workflowId],
    enabled: !!workflowId,
    queryFn: () =>
      apiClient<ApiResponse<Workflow>>(
        `/${workspaceId}/workflows/one/${workflowId}`,
      ),
  });
}

export function useGetWorkflowMeta(workspaceId: string) {
  return useQuery({
    queryKey: [queryKeys.workflowMeta, workspaceId],
    queryFn: () =>
      apiClient<ApiResponse<WorkflowMeta>>(`/${workspaceId}/workflows/meta`),
  });
}

export function useGetWorkflowAnalytics(
  workspaceId: string,
  workflowId?: string,
  enabled = true,
) {
  return useQuery({
    queryKey: [queryKeys.workflowRuns, workspaceId, "analytics", workflowId],
    enabled,
    queryFn: () =>
      apiClient<ApiResponse<WorkflowAnalytics[]>>(
        `/${workspaceId}/workflows/analytics/all${workflowId ? `?workflow_id=${workflowId}` : ""}`,
      ),
    staleTime: 0,
    refetchOnMount: "always",
  });
}

export function useGetWorkflowTemplates(workspaceId: string, enabled = true) {
  return useQuery({
    queryKey: [queryKeys.workflowTemplates, workspaceId],
    enabled,
    queryFn: () =>
      apiClient<ApiResponse<WorkflowTemplate[]>>(
        `/${workspaceId}/workflows/templates/all`,
      ),
  });
}

export function useGetWorkflowRuns(
  workspaceId: string,
  filters: WorkflowRunFilters,
  enabled = true,
) {
  const params = new URLSearchParams();
  if (filters.workflowId) params.set("workflow_id", filters.workflowId);
  if (filters.status) params.set("status", filters.status);
  params.set("page", String(filters.page || 1));
  params.set("limit", String(filters.limit || 20));
  return useQuery({
    queryKey: [queryKeys.workflowRuns, workspaceId, filters],
    enabled,
    queryFn: () =>
      apiClient<ApiResponse<PaginationResponse<WorkflowRun>>>(
        `/${workspaceId}/workflows/runs/all?${params.toString()}`,
      ),
    staleTime: 0,
    refetchOnMount: "always",
  });
}

export function useGetWorkflowRun(workspaceId: string, runId?: string | null) {
  return useQuery({
    queryKey: [queryKeys.workflowRun, workspaceId, runId],
    enabled: !!runId,
    queryFn: () =>
      apiClient<ApiResponse<WorkflowRun>>(
        `/${workspaceId}/workflows/runs/one/${runId}`,
      ),
  });
}

export function useGetWorkflowRunNodes(
  workspaceId: string,
  runId?: string,
  enabled = true,
) {
  return useQuery({
    queryKey: [queryKeys.workflowRun, workspaceId, runId, "nodes"],
    enabled: !!runId && enabled,
    queryFn: () =>
      apiClient<ApiResponse<WorkflowRunNode[]>>(
        `/${workspaceId}/workflows/runs/one/${runId}/nodes`,
      ),
  });
}

export function useRetryWorkflowNodeMutation(
  workspaceId: string,
  runId: string,
) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (nodeId: string) =>
      apiClient<ApiResponse<WorkflowRunNode>>(
        `/${workspaceId}/workflows/runs/${runId}/nodes/${nodeId}/retry`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow node retried"));
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowRun, workspaceId, runId, "nodes"],
        });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowRuns],
        });
      } else toast.error(data?.message || t("Could not retry the node"));
    },
  });
}

export type WorkflowDefinitionBody = {
  trigger_type: string;
  trigger_config: Record<string, unknown>;
  conditions: Record<string, unknown>;
  actions: Array<{ type: string; config: Record<string, unknown> }>;
  graph?: WorkflowGraph;
};

export function useSaveWorkflowDraftMutation(
  workspaceId: string,
  workflowId: string,
) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (body: WorkflowDefinitionBody) =>
      apiClient<ApiResponse<WorkflowDefinition>>(
        `/${workspaceId}/workflows/${workflowId}/draft`,
        { method: "POST", data: body },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow draft saved"));
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflow, workspaceId, workflowId],
        });
      } else toast.error(data?.message || t("Could not save the draft"));
    },
  });
}

export function usePublishWorkflowMutation(
  workspaceId: string,
  workflowId: string,
) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: () =>
      apiClient<ApiResponse<WorkflowVersion>>(
        `/${workspaceId}/workflows/${workflowId}/publish`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow published"));
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflow, workspaceId, workflowId],
        });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowVersions, workspaceId, workflowId],
        });
      } else toast.error(data?.message || t("Could not publish the workflow"));
    },
  });
}

export function useGetWorkflowVersions(
  workspaceId: string,
  workflowId?: string,
  enabled = true,
) {
  return useQuery({
    queryKey: [queryKeys.workflowVersions, workspaceId, workflowId],
    enabled: !!workflowId && enabled,
    queryFn: () =>
      apiClient<ApiResponse<WorkflowVersion[]>>(
        `/${workspaceId}/workflows/${workflowId}/versions`,
      ),
  });
}

export function useRollbackWorkflowVersionMutation(
  workspaceId: string,
  workflowId: string,
) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (versionId: string) =>
      apiClient<ApiResponse<WorkflowVersion>>(
        `/${workspaceId}/workflows/${workflowId}/versions/${versionId}/rollback`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow version rolled back"));
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflow, workspaceId, workflowId],
        });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowVersions, workspaceId, workflowId],
        });
      } else toast.error(data?.message || t("Could not roll back the version"));
    },
  });
}

export function useCreateWorkflowMutation(
  workspaceId: string,
  props: { onSuccess?: (wf: Workflow) => void },
) {
  const { t } = useTranslation();
  return useMutation({
    mutationKey: [queryKeys.workflows],
    mutationFn: (body: WorkflowWriteBody) =>
      apiClient<ApiResponse<Workflow>>(`/${workspaceId}/workflows/create`, {
        method: "POST",
        data: body,
      }),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow created successfully"));
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
        props.onSuccess?.(data.data);
      } else toast.error(data?.message || t("Could not create the workflow"));
    },
  });
}

export function useUpdateWorkflowMutation(
  workspaceId: string,
  props: { onSuccess?: (wf: Workflow) => void },
) {
  const { t } = useTranslation();
  return useMutation({
    mutationKey: [queryKeys.workflows],
    mutationFn: (body: WorkflowWriteBody & { id: string }) =>
      apiClient<ApiResponse<Workflow>>(`/${workspaceId}/workflows/update`, {
        method: "POST",
        data: body,
      }),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow updated successfully"));
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflow, workspaceId, data.data?.id],
        });
        props.onSuccess?.(data.data);
      } else toast.error(data?.message || t("Could not update the workflow"));
    },
  });
}

// Enabling/disabling is the most common workflow control, so it updates the
// list optimistically and rolls back if the server refuses.
export function useToggleWorkflowMutation(workspaceId: string) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: ({
      workflow,
      enabled,
    }: {
      workflow: Workflow;
      enabled: boolean;
    }) =>
      apiClient<ApiResponse<Workflow>>(`/${workspaceId}/workflows/update`, {
        method: "POST",
        data: {
          id: workflow.id,
          name: workflow.name,
          description: workflow.description,
          enabled,
          trigger_type: workflow.trigger_type,
          trigger_config: workflow.trigger_config,
          conditions: workflow.conditions,
          actions: workflow.actions,
          graph: workflow.graph,
        },
      }),
    onMutate: async ({ workflow, enabled }) => {
      const queryClient = getQueryClient();
      await queryClient.cancelQueries({ queryKey: [queryKeys.workflows] });
      const previous = queryClient.getQueriesData({
        queryKey: [queryKeys.workflows],
      });
      queryClient.setQueriesData({ queryKey: [queryKeys.workflows] }, (old) =>
        setWorkflowEnabled(old, workflow.id, enabled),
      );
      return { previous };
    },
    onError: (_error, _variables, context) => {
      const queryClient = getQueryClient();
      for (const [key, data] of context?.previous ?? [])
        queryClient.setQueryData(key, data);
      toast.error(t("Could not update the workflow"));
    },
    onSuccess: (data) => {
      if (data?.success)
        toast.success(data.message || t("Workflow updated successfully"));
      else toast.error(data?.message || t("Could not update the workflow"));
    },
    onSettled: () =>
      getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] }),
  });
}

export function useDeleteWorkflowMutation(workspaceId: string) {
  const { t } = useTranslation();
  return useMutation({
    mutationKey: [queryKeys.workflows],
    mutationFn: (workflowId: string) =>
      apiClient(`/${workspaceId}/workflows/delete/${workflowId}`, {
        method: "POST",
      }),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow deleted successfully"));
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
      } else toast.error(data?.message || t("Could not delete the workflow"));
    },
  });
}

export function useRunWorkflowMutation(
  workspaceId: string,
  props: { onViewRun?: (run: WorkflowRun) => void } = {},
) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (workflowId: string) =>
      apiClient<ApiResponse<WorkflowRun>>(
        `/${workspaceId}/workflows/${workflowId}/run`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow run started"), {
          action:
            props.onViewRun && data.data
              ? {
                  label: t("View run"),
                  onClick: () => props.onViewRun?.(data.data),
                }
              : undefined,
        });
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowRuns],
        });
        // the card's run count and last-run time come from the workflow list
        getQueryClient().invalidateQueries({ queryKey: [queryKeys.workflows] });
      } else toast.error(data?.message || t("Could not run the workflow"));
    },
  });
}

export function useTestWorkflowMutation(
  workspaceId: string,
  props: { onSuccess: (result: WorkflowTestResult) => void },
) {
  return useMutation({
    mutationFn: (body: {
      triggerType: string;
      triggerConfig: Record<string, unknown>;
      conditions: Record<string, unknown>;
      actions: Array<{ type: string; config: Record<string, unknown> }>;
      triggerPayload: Record<string, unknown>;
    }) =>
      apiClient<ApiResponse<WorkflowTestResult>>(
        `/${workspaceId}/workflows/test`,
        {
          method: "POST",
          data: {
            trigger_type: body.triggerType,
            trigger_config: body.triggerConfig,
            conditions: body.conditions,
            actions: body.actions,
            trigger_payload: body.triggerPayload,
          },
        },
      ),
    onSuccess: (data) => {
      if (data?.success) props.onSuccess(data.data);
    },
  });
}

export function useCancelWorkflowRunMutation(workspaceId: string) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (runId: string) =>
      apiClient<ApiResponse<null>>(
        `/${workspaceId}/workflows/runs/${runId}/cancel`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow run canceled"));
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowRuns],
        });
      } else toast.error(data?.message || t("Could not cancel the run"));
    },
  });
}

export function useRetryWorkflowRunMutation(workspaceId: string) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (runId: string) =>
      apiClient<ApiResponse<WorkflowRun>>(
        `/${workspaceId}/workflows/runs/${runId}/retry`,
        { method: "POST" },
      ),
    onSuccess: (data) => {
      if (data?.success) {
        toast.success(data.message || t("Workflow run retried"));
        getQueryClient().invalidateQueries({
          queryKey: [queryKeys.workflowRuns],
        });
      } else toast.error(data?.message || t("Could not retry the run"));
    },
  });
}
