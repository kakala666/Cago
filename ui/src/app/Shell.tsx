import { Outlet, useLocation, useNavigate, useParams } from "@tanstack/react-router";
import {
  HostCheckNotice,
  HostCheckStatusItem,
  hostCheckPath,
  useHostCheckNavMark,
} from "../features/host-check";
import { useState } from "react";
import {
  AppFrame,
  Callout,
  Code,
  EmptyState,
  NavRail,
  ShortcutHint,
  StatusBar,
  StatusBadge,
} from "../kit";
import { MachineState, useApi, useAppInfo, useCagodStatus, useMachines } from "../lib/api";
import { TerminalDock, useOpenTerminal, useToggleTerminals } from "../features/terminal";
import { useTranslation } from "../lib/i18n";
import { navEntries } from "./nav";
import { Search } from "./Search";
import { ShortcutsPanel } from "./ShortcutsPanel";
import { shortcuts, shownKeys, useShortcuts, type ShortcutContext } from "./shortcuts";

/**
 * The window around every page: the navigation rail, the page, the status
 * bar. The page shows once cagod answers; until then, why it does not. The
 * shortcuts work throughout, with the search and their panel over the page.
 */
export function Shell() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const cagod = useCagodStatus();
  const mismatch = cagod.data?.mismatch;
  const ready = cagod.data?.ready === true;
  const hostCheckMark = useHostCheckNavMark();
  const navigate = useNavigate();
  const { inBrowser } = useApi().app;
  const toggleTerminals = useToggleTerminals();
  const openTerminal = useOpenTerminal();
  const machines = useMachines();
  const { name: selectedName } = useParams({ strict: false });
  const [over, setOver] = useState<"search" | "shortcuts" | undefined>();

  const ctx: ShortcutContext = {
    go: ({ to, search }) => {
      setOver(undefined);
      // The registry's addresses are the route table's.
      void navigate({ to: to as "/", search: search as never });
    },
    openSearch: () => {
      setOver((o) => (o === "search" ? undefined : "search"));
    },
    openShortcuts: () => {
      setOver((o) => (o === "shortcuts" ? undefined : "shortcuts"));
    },
    toggleTerminals,
    openSelectedTerminal: () => {
      // The machine selected on the machines page, as its Terminal button
      // has it: one stopping cannot open one.
      if (!pathname.startsWith("/machines/")) return;
      const m = machines.data?.find((x) => x.name === selectedName);
      if (m === undefined || m.state === MachineState.MachineStopping) return;
      setOver(undefined);
      openTerminal(m.name);
    },
  };
  useShortcuts(ctx, inBrowser);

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
      statusBar={
        <Status
          ready={ready}
          reconnecting={cagod.data?.reconnecting === true}
          shortcuts={ctx}
          inBrowser={inBrowser}
        />
      }
    >
      {page}
      {over === "search" && (
        <Search
          onClose={() => {
            setOver(undefined);
          }}
        />
      )}
      <ShortcutsPanel
        open={over === "shortcuts"}
        onOpenChange={(open) => {
          setOver(open ? "shortcuts" : undefined);
        }}
        inBrowser={inBrowser}
      />
    </AppFrame>
  );
}

/** cagod's connection, the Machines, the common shortcuts, the version. */
function Status({
  ready,
  reconnecting,
  shortcuts: ctx,
  inBrowser,
}: {
  ready: boolean;
  reconnecting: boolean;
  shortcuts: ShortcutContext;
  inBrowser: boolean;
}) {
  const { t } = useTranslation();
  const info = useAppInfo();
  const hints = shortcuts.flatMap((s) =>
    s.statusKey !== undefined && s.run !== undefined
      ? [{ s, statusKey: s.statusKey, run: s.run }]
      : [],
  );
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
      end={
        <>
          {hints.map(({ s, statusKey, run }) => (
            <ShortcutHint
              key={s.id}
              chords={shownKeys(s, inBrowser)}
              label={t(statusKey)}
              onClick={() => {
                run(ctx);
              }}
            />
          ))}
          {info.data && <span>{t("status.version", { version: info.data.version })}</span>}
        </>
      }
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
