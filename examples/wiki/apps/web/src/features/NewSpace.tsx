import { useState } from "react";
import { useMutation } from "@connectrpc/connect-query";
import { Tabs } from "radix-ui";
import type { MetaSchema } from "@client/metaschema/v1/metaschema_pb";
import { starterTemplates as templates } from "@client/wiki/starters";
import { Published } from "./BlueprintFields";
import "../styles/new-space.css";
import { SpaceForm } from "@client/pages/Space";
import type { Space } from "@client/space/v1/space_pb";
import { createMetaSchema } from "@client/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { triggerRefresh } from "@client/refresh/v1/refresh-RefreshService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";
import { useViewDelivery } from "../app/useViewDelivery";

function TemplatePages({ pages }: { pages: readonly MetaSchema[] }) {
  if (!pages[0])
    return (
      <p className="self-center text-center text-quiet">
        从空白页开始，创建后再添加页面类型。
      </p>
    );
  return (
    <Tabs.Root className="template-pages" defaultValue={pages[0].schemaKey}>
      <Tabs.List aria-label="预览页面类型">
        {pages.map((page) => (
          <Tabs.Trigger
            type="button"
            value={page.schemaKey}
            key={page.schemaKey}
          >
            {page.title}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      {pages.map((page) => (
        <Tabs.Content key={page.schemaKey} value={page.schemaKey}>
          <Published schema={page} pages={[]} />
        </Tabs.Content>
      ))}
    </Tabs.Root>
  );
}

export default function NewSpace({
  switchSpace,
  refresh,
  open,
  notify,
}: Pick<WorkspaceProps, "switchSpace" | "refresh" | "open" | "notify">) {
  // Template creation may finish after this dialog closed or after
  // navigation from the account home, which has no workspace parent.
  const visit = useViewDelivery();
  const [slug] = useState(() => "space-" + crypto.randomUUID());
  const [template, select] = useState(templates[0]!);
  const blueprint = useMutation(createMetaSchema),
    publish = useMutation(triggerRefresh);
  async function seed(created: Space) {
    const createdTypes = new Map<string, string>();
    let view = template.pages.length ? "WikiPage" : "blueprints";
    try {
      for (const page of template.pages) {
        const properties = page.properties.map((p) => {
          if (!p.targetType) return p;
          const targetType = createdTypes.get(p.targetType);
          if (!targetType) throw new Error("关联的页面类型尚未创建");
          return { ...p, targetType };
        });
        const next = await blueprint.mutateAsync({
          metaSchema: { ...page, spaceId: created.id, properties },
        });
        createdTypes.set(page.schemaKey, next.id);
      }
      if (createdTypes.size) await publish.mutateAsync({ spaceId: created.id });
    } catch (e) {
      if (!visit.current()) return;
      notify("空间已创建，模板尚未完成。" + message(e));
      view = "blueprints";
    }
    if (!visit.current()) return;
    refresh();
    switchSpace(created.id, view);
  }
  return (
    <SpaceForm
      className="stack new-space"
      fields={["name"]}
      defaults={{ slug, refreshSchedule: "manual" }}
      labels={{ name: "给空间起个名字" }}
      placeholders={{ name: "未命名空间" }}
      submitLabel="创建空间"
      onCancel={() => open(null)}
      onSaved={seed}
    >
      <div className="template-picker">
        <fieldset>
          <legend>选择起始方式</legend>
          {templates.map((option) => (
            <label key={option.title}>
              <input
                type="radio"
                name="template"
                value={option.title}
                aria-label={option.title}
                checked={template === option}
                onChange={() => select(option)}
              />
              <option.icon size={16} aria-hidden />
              <span>{option.title}</span>
              {!!option.pages.length && (
                <small aria-hidden>{option.pages.length}</small>
              )}
            </label>
          ))}
        </fieldset>
        <TemplatePages key={template.title} pages={template.pages} />
      </div>
    </SpaceForm>
  );
}
