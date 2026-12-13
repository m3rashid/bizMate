"use client";

import { triggerOptions } from "./meta";
import { useGetWorkflowTemplates } from "@/api/workflows/client";
import { Button } from "@/components/lib/button";
import { PageLoader } from "@/components/lib/loaders";
import { Modal } from "@/components/lib/modal";
import { WorkflowTemplate } from "@/utils/types";
import { useTranslation } from "react-i18next";

export function WorkflowTemplateGallery(props: {
  open: boolean;
  setOpen: (open: boolean) => void;
  workspaceId: string;
  onUse: (template: WorkflowTemplate) => void;
}) {
  const { t } = useTranslation();
  const { data, isPending, isError, refetch } = useGetWorkflowTemplates(
    props.workspaceId,
  );

  const templates = data?.data ?? [];
  const triggers = triggerOptions(t);

  return (
    <Modal
      open={props.open}
      setOpen={props.setOpen}
      title={t("Workflow templates")}
      className="max-w-2xl"
    >
      <div className="flex max-h-[70vh] flex-col gap-3 overflow-y-auto p-4">
        <p className="text-sm text-disabled">
          {t("Start from a ready recipe and edit it to fit your workspace.")}
        </p>
        {isPending ? (
          <PageLoader />
        ) : isError ? (
          <div className="flex flex-col items-center gap-2 py-6 text-sm">
            <p className="text-danger">{t("Could not load the templates.")}</p>
            <Button
              type="button"
              size="small"
              variant="simple"
              onClick={() => refetch()}
            >
              {t("Try again")}
            </Button>
          </div>
        ) : templates.length === 0 ? (
          <p className="py-6 text-center text-sm text-disabled">
            {t("No templates available yet.")}
          </p>
        ) : (
          Object.entries(
            templates.reduce<Record<string, WorkflowTemplate[]>>(
              (groups, template) => {
                const category = template.category || t("Other");
                (groups[category] ??= []).push(template);
                return groups;
              },
              {},
            ),
          ).map(([category, items]) => (
            <div key={category} className="flex flex-col gap-2">
              <h3 className="text-sm font-semibold text-disabled">
                {t(category)}
              </h3>
              {items.map((template) => (
                <div
                  key={template.id}
                  className="border-cardBorder flex flex-col gap-2 rounded-md border p-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h3 className="font-semibold">{template.name}</h3>
                    <span className="text-xs text-disabled">
                      {triggers.find(
                        (trigger) => trigger.value === template.trigger_type,
                      )?.label ?? template.trigger_type}
                    </span>
                  </div>
                  <p className="text-sm">{template.description}</p>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs text-disabled">
                      {t("{{count}} actions", {
                        count: template.actions.length,
                      })}
                    </span>
                    <Button
                      type="button"
                      size="small"
                      onClick={() => props.onUse(template)}
                    >
                      {t("Use template")}
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          ))
        )}
      </div>
    </Modal>
  );
}
