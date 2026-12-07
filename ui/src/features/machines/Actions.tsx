import { Button, StartIcon, StopIcon } from "../../kit";
import { MachineState, useStartMachine, useStopMachine, type MachineRow } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { isBusy } from "./state";

/**
 * The Machine's main action: Stop while it runs or stops, Start otherwise;
 * disabled while it is on its way.
 */
export function StartStopButton({ machine: m }: { machine: MachineRow }) {
  const { t } = useTranslation();
  const start = useStartMachine();
  const stop = useStopMachine();
  const busy = isBusy(m.state) || start.isPending || stop.isPending;
  if (m.state === MachineState.MachineRunning || m.state === MachineState.MachineStopping) {
    return (
      <Button
        variant="quiet"
        icon={<StopIcon size="sm" />}
        disabled={busy}
        onClick={() => {
          stop.mutate(m.name);
        }}
      >
        {t("machines.stop")}
      </Button>
    );
  }
  return (
    <Button
      variant="quiet"
      icon={<StartIcon size="sm" />}
      disabled={busy}
      onClick={() => {
        start.mutate(m.name);
      }}
    >
      {t("machines.start")}
    </Button>
  );
}
