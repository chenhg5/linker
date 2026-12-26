import { useSyncExternalStore } from "react";

const active = () => document.visibilityState === "visible" && document.hasFocus();

function subscribe(changed: () => void) {
  window.addEventListener("focus", changed);
  window.addEventListener("blur", changed);
  document.addEventListener("visibilitychange", changed);
  return () => {
    window.removeEventListener("focus", changed);
    window.removeEventListener("blur", changed);
    document.removeEventListener("visibilitychange", changed);
  };
}

// useWindowActive: the window shows and has the focus, so somebody is
// likely looking. For motion that is not worth its cost otherwise.
export const useWindowActive = () => useSyncExternalStore(subscribe, active);
