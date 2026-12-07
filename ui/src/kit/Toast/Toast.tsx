import { Toast } from "@base-ui/react/toast";
import { useCallback, type ReactNode } from "react";
import { DoneIcon, ErrorIcon } from "../icons";
import s from "./Toast.module.css";

/** A short message that shows for a while at the corner of the window. */
export interface ToastMessage {
  title: string;
  description?: string;
  /** done: something worked; error: something failed. */
  tone?: "done" | "error";
}

/** Shows toasts for the UI below it; one, at the root. */
export function ToastProvider({ children }: { children: ReactNode }) {
  return (
    <Toast.Provider>
      {children}
      <Toast.Portal>
        <Toast.Viewport className={s.viewport}>
          <Toasts />
        </Toast.Viewport>
      </Toast.Portal>
    </Toast.Provider>
  );
}

function Toasts() {
  const { toasts } = Toast.useToastManager();
  return toasts.map((t) => {
    const tone = t.type === "error" ? "error" : "done";
    const Icon = tone === "error" ? ErrorIcon : DoneIcon;
    return (
      <Toast.Root key={t.id} toast={t} className={s.toast} data-tone={tone}>
        <span className={s.icon}>
          <Icon size="sm" />
        </span>
        <Toast.Content className={s.content}>
          <Toast.Title className={s.title} />
          <Toast.Description className={s.description} />
        </Toast.Content>
      </Toast.Root>
    );
  });
}

/** Shows a toast. */
export function useToast(): (message: ToastMessage) => void {
  const manager = Toast.useToastManager();
  return useCallback(
    (m: ToastMessage) => {
      manager.add({
        title: m.title,
        description: m.description,
        type: m.tone ?? "done",
        priority: m.tone === "error" ? "high" : "low",
      });
    },
    [manager],
  );
}
