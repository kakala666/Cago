import type { ParseKeys } from "i18next";
import type { StatusTone } from "../../kit";
import { HostCheckStatus, type HostCheck } from "../../lib/api";

/** How many checks failed, and how many warn. */
export interface Summary {
  failed: number;
  warned: number;
}

export function summarize(checks: readonly HostCheck[]): Summary {
  return {
    failed: checks.filter((c) => c.status === HostCheckStatus.HostCheckFailed).length,
    warned: checks.filter((c) => c.status === HostCheckStatus.HostCheckWarning).length,
  };
}

/** How a check's outcome shows: the badge's tone and its text. */
export function statusView(status: HostCheckStatus): { tone: StatusTone; key: ParseKeys } {
  switch (status) {
    case HostCheckStatus.HostCheckPassed:
      return { tone: "running", key: "hostCheck.status.pass" };
    case HostCheckStatus.HostCheckWarning:
      return { tone: "warning", key: "hostCheck.status.warn" };
    case HostCheckStatus.HostCheckFailed:
      return { tone: "error", key: "hostCheck.status.fail" };
    default:
      return { tone: "stopped", key: "hostCheck.status.unknown" };
  }
}
