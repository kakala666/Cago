// The fake Api creates Machines and Identities as cagod does, so pages
// that create them (the new-machine wizard) can be tested on it.
import { describe, expect, it } from "vitest";
import { createFake } from "./fake";
import { ApiError, MachineState, type UIEvents } from "./types";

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

  it("nothing when a test arranges a refusal", async () => {
    const refusal = new ApiError("not-found", "Identity ghost does not exist.", "identity", 5);
    const { api } = createFake({ machines: [], failures: { "machines.create": [refusal] } });

    await expect(api.machines.create(newMachine)).rejects.toBe(refusal);
    expect(await api.machines.list()).toEqual([]);
    // Only the next call.
    await api.machines.create(newMachine);
    expect((await api.machines.list()).map((m) => m.name)).toEqual(["play"]);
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
  });
});

// cagod's rules are tested in Go: the fake takes whatever it is given.
describe("the fake checks nothing", () => {
  it("takes any machine.yaml, keeping what it cannot read", async () => {
    const { api } = createFake({ machines: [] });
    const odd = newMachine.replace("cpus: 2", "cpus: 0") + "idleStop: soon\nmounts: [oops\n";

    await api.machines.create(odd);

    const settings = await api.machines.yamlToSettings(odd);
    expect(settings.resources.cpus).toBe(0);
    expect(settings.idleStop).toBe("soon");
    const back = await api.machines.settingsToYaml(odd, settings);
    expect(back).toContain("mounts: [oops");
  });

  it("refuses the calls a test arranges, in order", async () => {
    const { api, control } = createFake({ identities: [] });
    const yaml = "apiVersion: cago/v1\nkind: Identity\nname: team\n";
    const settings = await api.identities.yamlToSettings(yaml);
    const first = new ApiError("host-path/not-absolute", "not absolute", "ssh.keys[0]");
    const second = new ApiError("ssh-exclusive", "one or the other", "ssh");
    control.fail("identities.settingsToYaml", first);
    control.fail("identities.settingsToYaml", second);

    await expect(api.identities.settingsToYaml(yaml, settings)).rejects.toBe(first);
    await expect(api.identities.settingsToYaml(yaml, settings)).rejects.toBe(second);
    await expect(api.identities.settingsToYaml(yaml, settings)).resolves.toContain("name: team");
  });
});
