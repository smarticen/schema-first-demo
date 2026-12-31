import { useLayoutEffect, useMemo } from "react";
import { useLocation } from "react-router";

// A location key can be reused by Back. A committed visit cannot. Capture
// its callbacks before asynchronous work and retire them on departure.
export function createVisit() {
  let active = false;
  return {
    commit() {
      active = true;
      return () => {
        active = false;
      };
    },
    current: () => active,
    present<Args extends unknown[]>(effect: (...args: Args) => void) {
      return (...args: Args) => {
        if (active) effect(...args);
      };
    },
  };
}

export function useViewDelivery(dialog?: unknown) {
  const location = useLocation();
  const visit = useMemo(createVisit, [location, dialog]);
  // Never retire a visit during render. A blocked or abandoned navigation
  // leaves the original screen and its in-flight operations in place.
  useLayoutEffect(visit.commit, [visit]);
  return visit;
}
