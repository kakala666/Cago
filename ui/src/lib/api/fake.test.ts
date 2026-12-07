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

describe("the fake refuses invalid configurations", () => {
  // cagod's reason codes (config.Reason), each with the field it is about.
  it.each([
    ["no CPUs", "cpus: 2", "cpus: 0", "resources/cpus", "resources.cpus"],
    ["a memory size that is none", "memory: 4GiB", "memory: lots", "size", "resources.memory"],
    [
      "an idle time that is none",
      "disk: 20GiB",
      "disk: 20GiB\nidleStop: soon",
      "idle-stop",
      "idleStop",
    ],
    [
      "a proxy mode without a proxy",
      "disk: 20GiB",
      "disk: 20GiB\negress:\n  mode: proxy",
      "egress/proxy-required",
      "egress.proxy",
    ],
  ])("a Machine with %s: %s", async (_, from, to, code, field) => {
    const { api } = createFake({ machines: [] });
    await expect(api.machines.create(newMachine.replace(from, to))).rejects.toMatchObject({
      code,
      field,
    });
  });

  it("a form's mount with a relative guest path", async () => {
    const { api } = createFake({ machines: [] });
    const settings = await api.machines.yamlToSettings(newMachine);
    const mounts = [{ host: "C:/code", target: "code", writable: true, sync: false }];
    await expect(
      api.machines.settingsToYaml(newMachine, { ...settings, mounts }),
    ).rejects.toMatchObject({ code: "guest-path/not-absolute", field: "mounts[0].target" });
  });

  it("an Identity form's SSH key that is not an absolute path", async () => {
    const { api } = createFake({ identities: [] });
    const yaml = "apiVersion: cago/v1\nkind: Identity\nname: team\n";
    const settings = await api.identities.yamlToSettings(yaml);
    await expect(
      api.identities.settingsToYaml(yaml, {
        ...settings,
        ssh: { ...settings.ssh, keys: ["id_ed25519"] },
      }),
    ).rejects.toMatchObject({ code: "host-path/not-absolute", field: "ssh.keys[0]" });
  });

  it("a new Machine's invalid name", async () => {
    const { api } = createFake({ machines: [] });
    await expect(api.templates.newMachine("", "-play")).rejects.toMatchObject({
      code: "machine-name/must-start-with-letter",
      field: "name",
    });
  });
});
