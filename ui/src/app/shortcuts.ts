// The window's keyboard shortcuts. The terminal panel's Ctrl+` is its own
// (features/terminal), as a terminal would take the key otherwise.
import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { useWritesBlocked } from "../lib/api";

/** Whether the key is typed into a field, where it is the field's. */
function inField(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);
}

/** Ctrl+N (Cmd+N on macOS): the new-machine wizard, on the machines page. */
export function useShortcuts() {
  const navigate = useNavigate();
  const blocked = useWritesBlocked();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.ctrlKey !== e.metaKey && (e.ctrlKey || e.metaKey);
      if (!mod || e.shiftKey || e.altKey || e.key.toLowerCase() !== "n") return;
      if (inField(e.target)) return;
      // Even when creating is off, the window must not open another.
      e.preventDefault();
      if (blocked) return;
      void navigate({ to: "/machines", search: { newMachine: "" } });
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
    };
  }, [navigate, blocked]);
}
