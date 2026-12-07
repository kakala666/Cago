// How the rest of the UI shows the Host Checks: quietly when all pass, so
// they take no room; standing out when one warns or fails.
import { Button, Callout, StatusBadge, type NavRailMark } from "../../kit";
import { useHostChecks } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { summarize, type Summary } from "./summary";

/** The address of the host check page. */
export const hostCheckPath = "/host-check";

/** The checks' summary once they have run; undefined until then, or if they could not run. */
function useSummary(): Summary | undefined {
  const checks = useHostChecks();
  return checks.data && summarize(checks.data);
}

/** The mark on the host check page's navigation item. */
export function useHostCheckNavMark(): NavRailMark | undefined {
  const { t } = useTranslation();
  const summary = useSummary();
  if (!summary) return undefined;
  const count = summary.failed + summary.warned;
  if (count === 0) return { tone: "quiet", label: t("hostCheck.markPassed") };
  return {
    tone: summary.failed > 0 ? "error" : "warning",
    label: t("hostCheck.markProblems", { count }),
    count,
  };
}

/** The Host Checks in the status bar, linking to their page. */
export function HostCheckStatusItem() {
  const { t } = useTranslation();
  const summary = useSummary();
  if (!summary) return null;
  const count = summary.failed + summary.warned;
  const href = "#" + hostCheckPath;
  if (count === 0) {
    return <StatusBadge tone="running" label={t("hostCheck.statusPassed")} href={href} />;
  }
  return (
    <StatusBadge
      tone={summary.failed > 0 ? "error" : "warning"}
      label={t("hostCheck.statusProblems", { count })}
      href={href}
    />
  );
}

export interface HostCheckNoticeProps {
  /** Goes to the host check page. */
  onOpen: () => void;
}

/** A notice above the page when a check warns or fails; nothing otherwise. */
export function HostCheckNotice({ onOpen }: HostCheckNoticeProps) {
  const { t } = useTranslation();
  const summary = useSummary();
  if (!summary || summary.failed + summary.warned === 0) return null;
  const failed = summary.failed > 0;
  return (
    <Callout
      tone={failed ? "error" : "warning"}
      title={t(failed ? "hostCheck.noticeFailed" : "hostCheck.noticeWarned")}
      action={<Button onClick={onOpen}>{t("hostCheck.open")}</Button>}
    >
      {failed
        ? t("hostCheck.noticeFailedHint", { failed: summary.failed, warned: summary.warned })
        : t("hostCheck.noticeWarnedHint", { warned: summary.warned })}
    </Callout>
  );
}
