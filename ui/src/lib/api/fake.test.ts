// The fake Api creates Machines and Identities as cagod does, so pages
// that create them (the new-machine wizard) can be tested on it.
import { describe, expect, it } from "vitest";
import { createFake } from "./fake";
import { MachineState, type ApiError, type UIEvents } from "./types";

const newMachine = `apiVersion: cago/v1
kind: Machine
name: play
displayName: Play
identity: work
resources:
  cpus: 2
  memory: 4GiB
  disk: 20GiB
`;

describe("the fake creates", () => {
  it("a Machine from its whole configuration", async () => {
    const { api } = createFake({ machines: [] });
    const states: UIEvents["machine:state"][] = [];
    api.events.on("machine:state", (e) => states.push(e));

    const created = await api.machines.create(newMachine);

    expect(created.name).toBe("play");
    const config = await api.machines.config("play");
    expect(config.version).toBe(created.version);
    expect(config.yaml).toBe(newMachine);
    expect(config.settings.resources).toEqual({ cpus: 2, memory: "4GiB", disk: "20GiB" });
    expect(await api.machines.list()).toEqual([
      expect.objectContaining({
        name: "play",
        display: "Play",
        identity: "work",
        state: MachineState.MachineNotCreated,
      }),
    ]);
    expect(states).toEqual([
      expect.objectContaining({ machine: "play", state: MachineState.MachineNotCreated }),
    ]);
  });

  it("nothing from an invalid configuration", async () => {
    const { api } = createFake({ machines: [] });

    const err = await api.machines
      .create(newMachine.replace("identity: work", "identity: ghost"))
      .catch((e: unknown) => e as ApiError);

    expect(err).toMatchObject({ code: "not-found", field: "identity", line: 5 });
    expect(await api.machines.list()).toEqual([]);
    await api.machines.create(newMachine);
    await expect(api.machines.create(newMachine)).rejects.toMatchObject({
      code: "already-exists",
    });
  });

  it("an Identity from its whole configuration", async () => {
    const { api } = createFake({ identities: ["personal"] });
    const changes: UIEvents["identity:changed"][] = [];
    api.events.on("identity:changed", (e) => changes.push(e));

    const created = await api.identities.create(
      "apiVersion: cago/v1\nkind: Identity\nname: team\ndescription: 公司账号\n",
    );

    expect(created.name).toBe("team");
    expect(await api.identities.list()).toEqual([
      { name: "personal", description: "" },
      { name: "team", description: "公司账号" },
    ]);
    expect(changes).toEqual([
      expect.objectContaining({ identity: "team", version: created.version }),
    ]);
    await expect(
      api.identities.create("apiVersion: cago/v1\nkind: Identity\nname: team\n"),
    ).rejects.toMatchObject({ code: "already-exists" });
  });
});
