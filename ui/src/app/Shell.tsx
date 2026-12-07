import { Outlet, useLocation, useNavigate } from "@tanstack/react-router";
import {
  HostCheckNotice,
  HostCheckStatusItem,
  hostCheckPath,
  useHostCheckNavMark,
} from "../features/host-check";
import { AppFrame, Callout, Code, EmptyState, NavRail, StatusBar, StatusBadge } from "../kit";
import { MachineState, useAppInfo, useCagodStatus, useMachines } from "../lib/api";
import { TerminalDock } from "../features/terminal";
import { useTranslation } from "../lib/i18n";
import { navEntries } from "./nav";
import { useShortcuts } from "./shortcuts";

/**
 * The window around every page: the navigation rail, the page, the status
 * bar. The page shows once cagod answers; until then, why it does not.
 */
export function Shell() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const cagod = useCagodStatus();
  const mismatch = cagod.data?.mismatch;
  const ready = cagod.data?.ready === true;
  const hostCheckMark = useHostCheckNavMark();
  const navigate = useNavigate();
  useShortcuts();

  let page;
  if (cagod.isPending) {
    page = (
      <EmptyState title={t("cagod.connecting")}>
        <p>{t("cagod.connectingHint")}</p>
      </EmptyState>
    );
  } else if (cagod.isError || !cagod.data.ready) {
    page = (
      <Callout tone="error" title={t("cagod.failed")}>
        <p>{cagod.isError ? cagod.error.message : cagod.data.problem}</p>
        {cagod.data?.log && (
          <p>
            {t("cagod.log")} <Code>{cagod.data.log}</Code>
          </p>
        )}
      </Callout>
    );
  } else {
    page = <Outlet />;
  }

  return (
    <AppFrame
      nav={
        <NavRail
          label={t("nav.label")}
          items={navEntries.map((e) => ({
            key: e.id,
            label: t(e.labelKey),
            icon: e.icon,
            href: "#" + e.to,
            active: pathname === e.to || pathname.startsWith(e.to + "/"),
            mark: e.to === hostCheckPath && ready ? hostCheckMark : undefined,
          }))}
        />
      }
      banner={
        <>
          {mismatch && (
            <Callout tone="warning" title={t("cagod.mismatch")}>
              <p>
                {t("cagod.mismatchHint", {
                  ui: mismatch.ui,
                  cagod: mismatch.cagod,
                  pidFile: mismatch.pidFile ?? "cagod.pid",
                })}
              </p>
              <p>{t("cagod.mismatchWrites")}</p>
            </Callout>
          )}
          {/* On the host check page, the page itself says it all. */}
          {ready && pathname !== hostCheckPath && (
            <HostCheckNotice onOpen={() => void navigate({ to: hostCheckPath })} />
          )}
        </>
      }
      dock={ready && <TerminalDock />}
      statusBar={<Status ready={ready} reconnecting={cagod.data?.reconnecting === true} />}
    >
      {page}
    </AppFrame>
  );
}

/** cagod's connection, the Machines, the version. */
function Status({ ready, reconnecting }: { ready: boolean; reconnecting: boolean }) {
  const { t } = useTranslation();
  const info = useAppInfo();
  return (
    <StatusBar
      start={
        ready && (
          <>
            {reconnecting ? (
              <StatusBadge tone="busy" label={t("cagod.reconnecting")} />
            ) : (
              <StatusBadge tone="running" label={t("cagod.connected")} />
            )}
            <MachineCount />
            <HostCheckStatusItem />
          </>
        )
      }
      end={info.data && <span>{t("status.version", { version: info.data.version })}</span>}
    />
  );
}

function MachineCount() {
  const { t } = useTranslation();
  const { data } = useMachines();
  if (!data) return null;
  return (
    <span>
      {t("status.machines", {
        count: data.length,
        running: data.filter((m) => m.state === MachineState.MachineRunning).length,
      })}
    </span>
  );
}
