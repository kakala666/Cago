// lib/api: the only way to the UI's Go services (docs/ARCHITECTURE.md §10).
import {
  createFakeApi,
  sampleDetails,
  sampleFailures,
  sampleHostChecks,
  sampleConfigs,
  sampleMachines,
  sampleSnapshots,
} from "./fake";
import type { Api } from "./types";

export * from "./types";
export { updateCagod, updateDetail, updateMachine } from "./cache";
export {
  createFake,
  createFakeApi,
  passingHostChecks,
  sampleMachines,
  type FakeControl,
  type FakeOptions,
  type FakeIdentity,
  type FakeTerminal,
} from "./fake";
export {
  ApiProvider,
  queryKeys,
  useApi,
  useAppInfo,
  useSetLanguage,
  useUIPrefs,
  useCagodStatus,
  useWritesBlocked,
  useMachineDetail,
  useMachines,
  useRunningSince,
  useStartMachine,
  useStopMachine,
  useSettings,
  useSnapshotOperation,
  useSnapshots,
  useTakeSnapshot,
  useHostChecks,
  useCopyToClipboard,
  useIdentities,
  useMachineConfig,
  useConfigVersion,
  useSaveMachineConfig,
  useIdentityDetail,
  useIdentityConfig,
  useIdentityVersion,
  useSaveIdentityConfig,
  useCreateIdentity,
  useCreateMachine,
  useDeleteMachine,
  useDeleteIdentity,
  useIdentitySecret,
  useIdentitySecretStatus,
  useMachineSecretStatus,
  useSetProxyPassword,
  useToolPlan,
  useProxyAccount,
  useLocaleChoices,
  useTemplates,
  useTemplateConfig,
  useTools,
  useToolDetail,
} from "./context";
export { type FakeTool } from "./fakeTools";

/**
 * The Api for this run: in fake mode (`vite --mode fake`) the fake one with
 * sample data, in the language of `?lang=` or the browser; otherwise the real
 * one, which alone loads the bindings and the Wails runtime.
 */
export async function loadApi(): Promise<Api> {
  if (import.meta.env.MODE === "fake") {
    const lang =
      new URLSearchParams(window.location.search).get("lang") ?? window.navigator.language;
    return createFakeApi({
      machines: sampleMachines(),
      configs: sampleConfigs(),
      details: sampleDetails(),
      failStarts: sampleFailures(),
      hostChecks: sampleHostChecks(),
      snapshots: sampleSnapshots(),
      moveStorageMs: 1500,
      inBrowser: true,
      lang: lang.startsWith("zh") ? "zh" : "en",
    });
  }
  const { createWailsApi } = await import("./wails");
  return createWailsApi();
}
