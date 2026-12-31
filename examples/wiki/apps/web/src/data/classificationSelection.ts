import { create } from "@bufbuild/protobuf";
import {
  ClassificationSchema,
  type Classification,
} from "@client/source/v1/source_pb";
import type { FileLocation } from "@client/retrieval/v1/retrieval_pb";

// On the wire [] means the whole original, never "nothing selected".
// Keep that distinction in the form until the user has a valid selection.
export type ClassificationDraft = {
  targets: Classification[];
  whole: boolean;
};

export function classificationDraft(targets?: Classification[]) {
  if (!targets) return;
  return {
    targets,
    whole: targets.length === 1 && !targets[0]!.anchors.length,
  };
}

function targetKey() {
  return "target_" + crypto.randomUUID().slice(0, 12);
}

export function addTarget(
  draft: ClassificationDraft,
  locations: FileLocation[],
): ClassificationDraft {
  // Multi-target routes require explicit anchors. Freeze the existing
  // selection to the currently visible revision instead of clearing it.
  const targets = draft.targets.map((target) => ({
    ...target,
    key: target.key || targetKey(),
    anchors: draft.whole ? locations.map((l) => l.anchor) : target.anchors,
  }));
  targets.push(create(ClassificationSchema, { key: targetKey() }));
  return { targets, whole: !draft.targets.length };
}

export function targetSelection(
  item: Classification,
  whole: boolean,
  locations: FileLocation[],
) {
  const known = new Set(locations.map((l) => l.anchor));
  const checked = whole ? known : new Set(item.anchors);
  const selected = whole
    ? locations
    : locations.filter((l) => checked.has(l.anchor));
  const missing = item.anchors.filter((key) => !known.has(key));
  const detached = (key: string) => !known.has(key) || !checked.has(key);
  const assertions = Object.keys(item.assertionKeys).filter(detached);
  const conditions = item.conditions.filter(
    ({ anchor }) => anchor && anchor !== "*" && detached(anchor),
  );
  return {
    whole,
    checked,
    selected,
    missing,
    assertions,
    conditions,
    ready:
      (whole ? !item.anchors.length : !!selected.length) &&
      !missing.length &&
      !assertions.length &&
      !conditions.length,
  };
}
