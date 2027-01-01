import {
  Bird,
  CloudSun,
  Leaf,
  NotebookPen,
  PanelsTopLeft,
  Waves,
  type LucideIcon,
} from "lucide-react";

// The sample handbook's schema keys stay stable when their labels change.
const symbols = new Map<string, LucideIcon>([
  ["birds", Bird],
  ["sky", CloudSun],
  ["plants", Leaf],
  ["notes", NotebookPen],
  ["water", Waves],
]);

export function PageTypeIcon({
  type,
  size = 16,
}: {
  type: string;
  size?: number;
}) {
  const Icon = symbols.get(type) ?? PanelsTopLeft;
  return (
    <Icon aria-hidden className="page-symbol" data-type={type} size={size} />
  );
}
