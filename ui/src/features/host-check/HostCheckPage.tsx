import {
  Button,
  Callout,
  CommandList,
  DetailPage,
  DetailSection,
  EmptyState,
  RetryIcon,
  SinglePane,
  StatusBadge,
} from "../../kit";
import { HostCheckStatus, useCopyToClipboard, useHostChecks, type HostCheck } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { statusView, summarize } from "./summary";

/**
 * The Host Checks, as `cago doctor` shows them: each one's outcome and why,
 * and for a warning or failure the commands that fix it. They can be run
 * again, as after fixing something.
 */
export function HostCheckPage() {
  const { t } = useTranslation();
  const checks = useHostChecks();

  let subtitle: string | undefined;
  let body;
  if (checks.isPending) {
    body = null;
  } else if (checks.isError) {
    body = (
      <Callout tone="error" title={t("hostCheck.loadFailed")}>
        {checks.error.message}
      </Callout>
    );
  } else if (checks.data.length === 0) {
    body = <EmptyState title={t("hostCheck.nothing")} />;
  } else {
    const { failed, warned } = summarize(checks.data);
    subtitle =
      failed + warned === 0 ? t("hostCheck.passed") : t("hostCheck.problems", { failed, warned });
    body = checks.data.map((c, i) => <Check key={`${c.name}-${String(i)}`} check={c} />);
  }

  return (
    <SinglePane>
      <DetailPage
        title={t("hostCheck.title")}
        subtitle={subtitle}
        aside={
          <Button
            icon={<RetryIcon size="sm" />}
            disabled={checks.isFetching}
            onClick={() => {
              void checks.refetch();
            }}
          >
            {t("hostCheck.recheck")}
          </Button>
        }
      >
        {body}
      </DetailPage>
    </SinglePane>
  );
}

function Check({ check: c }: { check: HostCheck }) {
  const { t } = useTranslation();
  const copy = useCopyToClipboard();
  const view = statusView(c.status);
  const showFixes = c.status !== HostCheckStatus.HostCheckPassed && c.fixes.length > 0;
  return (
    <DetailSection title={c.title} aside={<StatusBadge tone={view.tone} label={t(view.key)} />}>
      <p>{c.message}</p>
      {showFixes && (
        <>
          <p>{t("hostCheck.fix")}</p>
          <CommandList
            label={t("hostCheck.fixesLabel")}
            commands={c.fixes}
            copyLabel={t("hostCheck.copy")}
            copiedLabel={t("hostCheck.copied")}
            onCopy={(command) => copy.mutateAsync(command)}
          />
        </>
      )}
    </DetailSection>
  );
}
