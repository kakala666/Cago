// Secret values pass through the request cache only while they are sent.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { ApiProvider, useIdentitySecret, useSetProxyPassword } from "./context";
import { createFake, type FakeOptions } from "./fake";
import { ApiError, MachineState } from "./types";

const proxied = `apiVersion: cago/v1
kind: Machine
name: work
egress:
  mode: proxy
  proxy: http://alice@proxy.example:3128
`;

function setup(opts: FakeOptions) {
  const { api } = createFake(opts);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <ApiProvider api={api}>{children}</ApiProvider>
    </QueryClientProvider>
  );
  /** Whether the value is anywhere in the request cache. */
  const cached = (value: string) =>
    qc
      .getMutationCache()
      .getAll()
      .some((m) => JSON.stringify(m.state).includes(value));
  return { wrapper, cached };
}

describe("secrets in the request cache", () => {
  it("keeps no identity secret once it is set", async () => {
    const { wrapper, cached } = setup({ identities: [{ name: "team" }] });
    const { result } = renderHook(() => useIdentitySecret("team"), { wrapper });

    await act(() => result.current.mutateAsync({ name: "GH_TOKEN", value: "sk-secret-1" }));

    expect(cached("sk-secret-1")).toBe(false);
  });

  it("keeps no identity secret when setting it fails", async () => {
    const { wrapper, cached } = setup({
      identities: [{ name: "team" }],
      failures: { "identities.setSecret": [new ApiError("secret-store", "locked")] },
    });
    const { result } = renderHook(() => useIdentitySecret("team"), { wrapper });

    await act(async () => {
      await expect(
        result.current.mutateAsync({ name: "GH_TOKEN", value: "sk-secret-2" }),
      ).rejects.toThrow();
    });

    expect(cached("sk-secret-2")).toBe(false);
  });

  it("keeps no proxy password once it is stored, or not", async () => {
    const { wrapper, cached } = setup({
      machines: [{ name: "work", state: MachineState.MachineStopped, ports: 0 }],
      configs: { work: proxied },
      failProxyPasswords: 1,
    });
    const { result } = renderHook(() => useSetProxyPassword("work"), { wrapper });

    await act(async () => {
      await expect(result.current.mutateAsync("pw-failed")).rejects.toThrow();
    });
    await act(() => result.current.mutateAsync("pw-stored"));

    expect(cached("pw-failed")).toBe(false);
    expect(cached("pw-stored")).toBe(false);
  });
});
