import { ui } from "@client/pages/actions";
import { SelectField } from "../components/controls";
import { usePageTitleLookup } from "../data/pageTitles";
import type { WorkspaceInfo } from "../app/workspace";
import { linkedOwners, matchesLink, ownerCaption } from "../data/orderDraft";
import { useOrderPage } from "./OrderPage";

type RelationProps = {
  info: Pick<WorkspaceInfo, "id" | "pages">;
  choices: string[];
  selected: string;
  choose: (value: string) => void;
  label: string;
  targetType: string;
  retrySelected?: () => void;
};

export function RelatedOwner({
  info: { id, pages },
  choices,
  selected,
  choose,
  label,
  targetType,
  retrySelected,
}: RelationProps) {
  const page = useOrderPage(choices, "已关联对象");
  const visible = page.entries.map((e) => e.value);
  if (selected && !visible.includes(selected)) visible.unshift(selected);
  const { known, missing } = linkedOwners(choices, visible, pages, targetType);
  const lookup = usePageTitleLookup(id, missing, { poll: false });
  for (const [key, item] of lookup.pages)
    if (matchesLink(item, key, targetType)) known.set(key, item);
  if (retrySelected) known.delete(selected);
  // An exact directory lookup omits unavailable pages instead of returning 404.
  const incomplete = !lookup.pending && lookup.pages.size < missing.length;
  return (
    <>
      <SelectField
        label={label}
        value={selected}
        onChange={(e) => choose(e.target.value)}
      >
        <option value="">
          {choices.length ? "选择已关联对象" : "这个主题还没有对应关联"}
        </option>
        {visible.map((key) => {
          const item = known.get(key);
          const caption = item
            ? ownerCaption(item, known.values(), !!page.controls)
            : lookup.pending && missing.includes(key)
              ? "正在读取关联对象…"
              : "关联对象待核对";
          return (
            <option key={key} value={key} disabled={!item}>
              {caption}
            </option>
          );
        })}
      </SelectField>
      {page.controls}
      {(incomplete || retrySelected) &&
        ui.plain("重新读取关联对象", () => {
          if (incomplete) lookup.refetch();
          retrySelected?.();
        })}
    </>
  );
}
