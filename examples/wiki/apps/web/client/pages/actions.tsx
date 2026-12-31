/** @jsxRuntime automatic */
import type { ComponentProps, ReactNode } from "react";
import type { LucideIcon } from "lucide-react";
import { DropdownMenu as Menu } from "radix-ui";
import type { DescMethod } from "@bufbuild/protobuf";
import { services } from "@client/sdk";

type Mark = { icon?: LucideIcon; size?: number };
type Button = ComponentProps<"button">;
type Extra = Omit<Button, "type" | "onClick" | "children" | "dangerouslySetInnerHTML"> & Mark;

// A submit is explicit. Ordinary commands never submit a surrounding form.
function button(className: string) {
  return (label: ReactNode, run: Button["onClick"] | "submit", options: Extra = {}) => {
    const { icon: Icon, size = 15, key, ...props } = options;
    const invoke = run === "submit" ? undefined : run;
    return <button key={key} className={className} {...props}
      type={run === "submit" ? "submit" : "button"} onClick={invoke}>
      {Icon && <Icon size={size} />}{label}
    </button>;
  };
}

export const ui = {
  ["button"]: button("btn"),
  ["create"]: button("btn btn-primary push"),
  ["crumb"]: button("truncate"),
  ["danger"]: button("btn btn-danger"),
  ["icon"]: button("icon-btn"),
  ["link"]: button("text-link"),
  ["muted"]: button("plain-action muted"),
  ["outline"]: button("btn btn-outline"),
  ["plain"]: button("plain-action"),
  ["primary"]: button("btn btn-primary"),
  ["secondary"]: button("plain-action secondary"),
};

type MenuOptions = Omit<ComponentProps<typeof Menu.Item>, "onSelect" | "children" | "dangerouslySetInnerHTML"> & Mark;
export function item(label: ReactNode, run: () => void, options: MenuOptions = {}) {
  const { icon: Icon, size = 15, key, ...props } = options;
  return <Menu.Item key={key} {...props} onSelect={run}>
    {Icon && <Icon size={size} />}{label}
  </Menu.Item>;
}

type PopupProps = ComponentProps<typeof Menu.Content> & { trigger: ComponentProps<typeof Menu.Trigger> };
export function Popup({ trigger, children, ...props }: PopupProps) {
  return <Menu.Root>
    <Menu.Trigger {...trigger} />
    <Menu.Portal>
      <Menu.Content className="popup" align="end" sideOffset={5} {...props}>{children}</Menu.Content>
    </Menu.Portal>
  </Menu.Root>;
}
// Re-evaluate the caller's current scoped access at render time. The server
// still checks the RPC. Presentation never grants access or performs a write.
type Access = { can(method: DescMethod): boolean };
export const guarded = {
  ["classify"](access: Access, run: () => void, options: Extra & { label?: ReactNode } = {}) {
    if (!access.can(services["source.v1.SourceService"].method.classifyDocument)) return null;
    const { label = "归类", ...props } = options;
    return ui["plain"](label, run, props);
  },
  ["editSource"](access: Access, run: () => void, options: MenuOptions & { label?: ReactNode } = {}) {
    if (!access.can(services["source.v1.SourceService"].method.updateSource)) return null;
    const { label = "编辑来源", ...props } = options;
    return item(label, run, props);
  },
  ["invite"](access: Access, run: () => void, options: Extra & { label?: ReactNode } = {}) {
    if (!access.can(services["space.v1.SpaceService"].method.inviteMember)) return null;
    const { label = "邀请成员", ...props } = options;
    return ui["primary"](label, run, props);
  },
  ["manageDocument"](access: Access, run: () => void, options: MenuOptions & { label?: ReactNode } = {}) {
    if (!access.can(services["wiki.v1.WikiService"].method.saveLibraryItem)) return null;
    const { label = "重命名、移动或删除", ...props } = options;
    return item(label, run, props);
  },
  ["newSource"](access: Access, run: () => void, options: Extra & { label?: ReactNode } = {}) {
    if (!access.can(services["source.v1.SourceService"].method.createSource)) return null;
    const { label = "添加数据源", ...props } = options;
    return ui["create"](label, run, props);
  },
  ["newSpace"](access: Access, run: () => void, options: MenuOptions & { label?: ReactNode } = {}) {
    if (!access.can(services["space.v1.SpaceService"].method.createSpace)) return null;
    const { label = "新建空间", ...props } = options;
    return item(label, run, props);
  },
  ["remove"](access: Access, run: () => void, options: MenuOptions & { label?: ReactNode } = {}) {
    if (!access.can(services["source.v1.SourceService"].method.deleteSource)) return null;
    const { label = "移除来源", ...props } = options;
    return item(label, run, props);
  },
  ["retry"](access: Access, run: () => void, options: Extra & { label?: ReactNode } = {}) {
    if (!access.can(services["refresh.v1.RefreshService"].method.retryFailedItems)) return null;
    const { label = "重试失败项", ...props } = options;
    return ui["outline"](label, run, props);
  },
  ["sync"](access: Access, run: () => void, options: MenuOptions & { label?: ReactNode } = {}) {
    if (!access.can(services["source.v1.SourceService"].method.syncSource)) return null;
    const { label = "立即同步", ...props } = options;
    return item(label, run, props);
  },
};
