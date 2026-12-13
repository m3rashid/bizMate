"use client";

import {
  useGetWorkflowAnalytics,
  useGetWorkflows,
} from "@/api/workflows/client";
import { Drawer } from "@/components/lib/drawer";
import { PageLoader } from "@/components/lib/loaders";
import { useTranslation } from "react-i18next";

function formatDuration(seconds: number) {
  if (!seconds) return "0s";
  return seconds < 60
    ? `${Math.round(seconds)}s`
    : `${(seconds / 60).toFixed(1)}m`;
}

export function WorkflowAnalyticsDrawer(props: {
  open: boolean;
  setOpen: (open: boolean) => void;
  workspaceId: string;
}) {
  const { t } = useTranslation();
  const { data, isPending } = useGetWorkflowAnalytics(
    props.workspaceId,
    undefined,
    props.open,
  );
  const { data: workflows } = useGetWorkflows(props.workspaceId, {
    page: 1,
    limit: 50,
  });

  const names = Object.fromEntries(
    (workflows?.data?.docs ?? []).map((workflow) => [
      workflow.id,
      workflow.name,
    ]),
  );
  const rows = data?.data ?? [];

  return (
    <Drawer
      open={props.open}
      setOpen={props.setOpen}
      from="right"
      title={t("Workflow analytics")}
      className="w-full max-w-xl"
    >
      <div className="flex h-full flex-col gap-3 overflow-y-auto p-4">
        {isPending ? (
          <PageLoader />
        ) : rows.length === 0 ? (
          <p className="text-sm text-disabled">{t("No runs yet.")}</p>
        ) : (
          rows.map((row) => {
            const total = row.total_runs || 1;
            const rate = Math.round((row.succeeded / total) * 100);
            return (
              <div
                key={row.workflow_id}
                className="border-cardBorder rounded-md border p-3"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="font-medium">
                    {names[row.workflow_id] ?? row.workflow_id}
                  </span>
                  <span className="text-xs text-disabled">
                    {t("{{count}} runs", { count: row.total_runs })}
                  </span>
                </div>
                <div className="mt-2 grid grid-cols-2 gap-2 text-xs sm:grid-cols-4">
                  <span>
                    {t("Success rate")}: {rate}%
                  </span>
                  <span className="text-danger">
                    {t("Failed")}: {row.failed}
                  </span>
                  <span>
                    {t("Canceled")}: {row.canceled}
                  </span>
                  <span>
                    {t("Average duration")}: {formatDuration(row.avg_seconds)}
                  </span>
                </div>
                {row.top_errors.length > 0 ? (
                  <ul className="mt-2 list-disc ps-5 text-xs text-danger">
                    {row.top_errors.slice(0, 3).map((reason, index) => (
                      <li key={index}>
                        {reason.error} ({reason.failures})
                      </li>
                    ))}
                  </ul>
                ) : null}
              </div>
            );
          })
        )}
      </div>
    </Drawer>
  );
}
