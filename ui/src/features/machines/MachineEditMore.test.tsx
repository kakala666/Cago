// Editing the rest of a Machine's settings: mounts, port forwards, egress,
// tools and locale.
import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  ApiError,
  EgressMode,
  ImageKind,
  MachineState,
  type FakeOptions,
  type MachineDetail,
  type MachineSettings,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

vi.mock("../../kit/YamlEditor/YamlEditor", async () => ({
  YamlEditor: (await import("../../test/fakeYamlEditor")).FakeYamlEditor,
}));

const work: MachineDetail = {
  name: "work",
  resources: { cpus: 4, memory: "8GiB", disk: "100GiB" },
  image: ImageKind.ImageGolden,
  egress: { mode: EgressMode.EgressDirect },
  hostAccess: [],
  defaultTools: true,
  tools: [],
  installedTools: [],
  ports: [],
  mounts: [],
};

const workYaml = `apiVersion: cago/v1
kind: Machine
name: work
resources:
  cpus: 4
  memory: 8GiB
  disk: 100GiB
egress:
  mode: direct
mounts: [{"host":"D:/data","target":"/data"}]
portForwards: [{"guest":5432,"host":15432}]
env:
  EDITOR: vim
`;

async function openEditor(opts: Partial<FakeOptions> & { yaml?: string } = {}) {
  const r = await renderApp("/machines/work", {
    machines: [{ name: "work", state: MachineState.MachineStopped, ports: 0 }],
    details: { work },
    configs: { work: opts.yaml ?? workYaml },
    manual: true,
    ...opts,
  });
  const page = await screen.findByRole("article");
  await r.user.click(
    await within(page).findByRole("button", { name: opts.lang === "zh" ? "编辑" : "Edit" }),
  );
  await screen.findByRole("tab", { name: opts.lang === "zh" ? "表单" : "Form" });
  return r;
}

/** A plan that adds the CJK fonts for a language that wants them, without the default tools. */
const fontsWithoutDefaults = (s: MachineSettings) =>
  !s.defaultTools && /^(zh|ja)_/.test(s.locale.language) ? { localeTools: ["cjk-fonts"] } : {};

const section = (name: string) => screen.getByRole("region", { name });
const savedYaml = (fake: { saved: [string, string][] }) => fake.saved.at(-1)?.[1] ?? "";

describe("editing mounts", () => {
  it("adds a mount, browsing for its folder, and removes one", async () => {
    const { user, fake } = await openEditor({ chosenFolder: "D:/code/app" });
    const mounts = section("Mounts");
    expect(within(mounts).getByRole("group", { name: "Mount 1" })).toBeVisible();

    await user.click(within(mounts).getByRole("button", { name: "Add a mount" }));
    const added = within(mounts).getByRole("group", { name: "Mount 2" });
    await user.click(within(added).getByRole("button", { name: "Browse…" }));
    await waitFor(() => {
      expect(within(added).getByLabelText("Host folder")).toHaveValue("D:/code/app");
    });
    await user.type(within(added).getByLabelText("Path in the machine"), "/work/app");
    await user.click(within(added).getByRole("switch", { name: "Writable" }));
    await user.click(within(added).getByRole("switch", { name: "Sync" }));
    await user.click(
      within(within(mounts).getByRole("group", { name: "Mount 1" })).getByRole("button", {
        name: "Remove this mount",
      }),
    );

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    const yaml = savedYaml(fake);
    expect(yaml).toContain('"host":"D:/code/app","target":"/work/app","writable":true,"sync":true');
    expect(yaml).not.toContain("/data");
    expect(yaml).toContain("EDITOR: vim");
  });

  it("shows cagod's refusal of a synced home directory at the top", async () => {
    const { user, fake } = await openEditor();
    const mounts = section("Mounts");
    const first = within(mounts).getByRole("group", { name: "Mount 1" });
    await user.clear(within(first).getByLabelText("Path in the machine"));
    await user.type(within(first).getByLabelText("Path in the machine"), "/home/cago");
    await user.click(within(first).getByRole("switch", { name: "Sync" }));
    // cagod does not say which field.
    fake.fail(
      "machines.saveConfig",
      new ApiError(
        "sync-mount",
        "Invalid configuration: mount /home/cago cannot sync: it covers the home directory, which starting a sync would empty",
      ),
    );

    await user.click(screen.getByRole("button", { name: "Save" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("covers the home directory");
    expect(fake.saved).toHaveLength(0);
  });

  it("drops a save's error about a mount's field once that field is changed", async () => {
    const { user, fake } = await openEditor({
      yaml: workYaml.replace(
        'mounts: [{"host":"D:/data","target":"/data"}]',
        'mounts: [{"host":"D:/data","target":"/data"},{"host":"data2","target":"/data2"}]',
      ),
    });
    const second = within(section("Mounts")).getByRole("group", { name: "Mount 2" });
    const host = within(second).getByLabelText("Host folder");
    await user.type(host, "x");
    const refusal = '"data2x" is not an absolute path.';
    fake.fail(
      "machines.saveConfig",
      new ApiError("host-path/not-absolute", refusal, "mounts[1].host"),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await within(second).findByText(refusal)).toBeVisible();

    // Its other fields, and the other mount, leave it.
    await user.type(within(second).getByLabelText("Path in the machine"), "x");
    const first = within(section("Mounts")).getByRole("group", { name: "Mount 1" });
    await user.type(within(first).getByLabelText("Path in the machine"), "x");
    expect(within(second).getByText(refusal)).toBeVisible();

    await user.clear(host);
    await user.type(host, "D:/data2");
    expect(within(second).queryByText(refusal)).toBeNull();
    expect(host).not.toHaveAttribute("aria-invalid", "true");
  });
});

describe("editing port forwards", () => {
  it("adds and removes rules, which take effect at the next start", async () => {
    const { user, fake } = await openEditor();
    const ports = section("Port forwards");
    await user.click(
      within(within(ports).getByRole("group", { name: "Port forward 1" })).getByRole("button", {
        name: "Remove this port forward",
      }),
    );
    await user.click(within(ports).getByRole("button", { name: "Add a port forward" }));
    const added = within(ports).getByRole("group", { name: "Port forward 1" });
    await user.type(within(added).getByLabelText("Port in the machine"), "3000");
    await user.type(within(added).getByLabelText("Port on the host"), "3001");
    await user.click(within(added).getByRole("switch", { name: "Open to the local network" }));

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    const yaml = savedYaml(fake);
    expect(yaml).toContain('portForwards: [{"guest":3000,"host":3001,"lan":true}]');
    expect(yaml).not.toContain("5432");
  });
});

/** The Go side's answer: only alice's address names a user. */
const aliceHasUser: FakeOptions["proxyAccount"] = (_, after) => ({
  hasUser: after.proxy === "http://alice@proxy.example:3128",
  passwordNeeded: true,
});

describe("editing the egress", () => {
  it("asks for the proxy's address, and its password apart, only for a proxy", async () => {
    const { user, fake } = await openEditor({ proxyAccount: aliceHasUser });
    const egress = section("Egress");
    expect(within(egress).queryByLabelText("Proxy address")).toBeNull();

    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    expect(within(egress).queryByLabelText("Proxy password")).toBeNull();
    await user.type(
      within(egress).getByLabelText("Proxy address"),
      "http://alice@proxy.example:3128",
    );
    await user.type(within(egress).getByLabelText("Proxy password"), "hunter2");

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    const yaml = savedYaml(fake);
    expect(yaml).toContain("mode: proxy");
    expect(yaml).toContain("proxy: http://alice@proxy.example:3128");
    expect(yaml).not.toContain("hunter2");
    expect(fake.proxyPasswords).toEqual({ work: "hunter2" });
  });

  it("offers to retry a password that could not be stored, the settings saved", async () => {
    const { user, fake } = await openEditor({ failProxyPasswords: 1, proxyAccount: aliceHasUser });
    const egress = section("Egress");
    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    await user.type(
      within(egress).getByLabelText("Proxy address"),
      "http://alice@proxy.example:3128",
    );
    await user.type(within(egress).getByLabelText("Proxy password"), "hunter2");

    await user.click(screen.getByRole("button", { name: "Save" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("The settings are saved, but not the proxy password");
    expect(alert).toHaveTextContent("credential store cannot be reached");
    expect(fake.saved).toHaveLength(1);
    await user.click(within(alert).getByRole("button", { name: "Retry" }));
    await screen.findByText("They take effect the next time it starts.");
    expect(fake.proxyPasswords).toEqual({ work: "hunter2" });
  });

  it("does not store a password typed for an address that, as saved, names no user", async () => {
    const { user, fake } = await openEditor({ proxyAccount: aliceHasUser });
    const egress = section("Egress");
    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    const address = within(egress).getByLabelText("Proxy address");
    await user.type(address, "http://alice@proxy.example:3128");
    await user.type(within(egress).getByLabelText("Proxy password"), "hunter2");
    await user.clear(address);
    await user.type(address, "http://proxy.example:3128");
    await waitFor(() => {
      expect(within(egress).queryByLabelText("Proxy password")).toBeNull();
    });

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    expect(savedYaml(fake)).toContain("proxy: http://proxy.example:3128");
    expect(fake.proxyPasswords).toEqual({});
  });

  it("says at once what is wrong with an address, as saving would, and only once", async () => {
    const wrong = "proxy: want a URL such as http://proxy.example:3128";
    const { user, fake } = await openEditor({
      // The Go side's answer: an address without a scheme is not valid.
      proxyAccount: (_, after) =>
        after.proxy.startsWith("http://")
          ? {}
          : { problem: { code: "invalid-config", message: wrong, field: "egress.proxy" } },
    });
    const egress = section("Egress");
    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    // Not before anything is typed.
    expect(within(egress).queryByText(wrong)).toBeNull();
    const address = within(egress).getByLabelText("Proxy address");

    await user.type(address, "proxy.example");
    expect(await within(egress).findByText(wrong)).toBeVisible();
    expect(address).toHaveAttribute("aria-invalid", "true");

    await user.clear(address);
    await user.type(address, "http://proxy.example:3128");
    await waitFor(() => {
      expect(within(egress).queryByText(wrong)).toBeNull();
    });

    await user.clear(address);
    await user.type(address, "proxy.example");
    await within(egress).findByText(wrong);
    fake.fail("machines.saveConfig", new ApiError("invalid-config", wrong, "egress.proxy"));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
    });
    expect(within(egress).getAllByText(wrong)).toHaveLength(1);
    expect(fake.saved).toHaveLength(0);
    // The refusal was cagod's: the next save goes through.
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("They take effect the next time it starts.");
  });

  it("drops a save's error about the address once it is changed, under the check as typed", async () => {
    const wrong = "proxy: want a URL such as http://proxy.example:3128";
    const refused = "proxy: p cannot be reached";
    const { user, fake } = await openEditor({
      proxyAccount: (_, after) =>
        after.proxy.startsWith("http://")
          ? {}
          : { problem: { code: "invalid-config", message: wrong, field: "egress.proxy" } },
    });
    const egress = section("Egress");
    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    const address = within(egress).getByLabelText("Proxy address");
    await user.type(address, "http://p:1");
    fake.fail("machines.saveConfig", new ApiError("invalid-config", refused, "egress.proxy"));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await within(egress).findByText(refused)).toBeVisible();

    // The check as typed speaks for the address now…
    await user.clear(address);
    await user.type(address, "p");
    expect(await within(egress).findByText(wrong)).toBeVisible();
    expect(within(egress).queryByText(refused)).toBeNull();
    // …and once it is happy, the save's refusal does not come back.
    await user.clear(address);
    await user.type(address, "http://p:2");
    await waitFor(() => {
      expect(within(egress).queryByText(wrong)).toBeNull();
    });
    expect(within(egress).queryByText(refused)).toBeNull();
    expect(address).not.toHaveAttribute("aria-invalid", "true");
  });
});

describe("the proxy password stored", () => {
  const proxied: MachineDetail = {
    ...work,
    egress: { mode: EgressMode.EgressProxy, proxy: "http://alice@proxy.example:3128" },
  };
  const proxiedYaml = workYaml.replace(
    "mode: direct",
    "mode: proxy\n  proxy: http://alice@proxy.example:3128",
  );
  const openProxied = (opts: Partial<FakeOptions> = {}) =>
    openEditor({
      details: { work: proxied },
      yaml: proxiedYaml,
      proxyPasswords: { work: "hunter2" },
      // The Go side's answer: bob is another account than alice saved.
      // The Go side's answer: bob is another account than alice saved, and
      // any address but alice's drops her password.
      proxyAccount: (before, after) => {
        const alice = before.proxy === "http://alice@proxy.example:3128";
        return {
          hasUser: after.proxy.includes("@"),
          passwordNeeded: alice && after.proxy.startsWith("http://bob@"),
          passwordDropped: alice && after.proxy !== before.proxy,
        };
      },
      ...opts,
    });
  const dropped = "Saving deletes the proxy password stored for this machine.";

  it("says a save deletes it, for an egress it is no longer for", async () => {
    const { user } = await openProxied();
    const egress = section("Egress");
    await within(egress).findByText("Stored password: Set.");
    expect(within(egress).queryByText(dropped)).toBeNull();

    await user.selectOptions(within(egress).getByLabelText("Egress"), "offline");
    expect(await within(egress).findByText(dropped)).toBeVisible();

    await user.selectOptions(within(egress).getByLabelText("Egress"), "proxy");
    await user.type(
      within(egress).getByLabelText("Proxy address"),
      "http://alice@proxy.example:3128",
    );
    await waitFor(() => {
      expect(within(egress).queryByText(dropped)).toBeNull();
    });
  });

  it("does not say so when there is none", async () => {
    const { user } = await openProxied({ proxyPasswords: {} });
    const egress = section("Egress");
    await within(egress).findByText("Stored password: Not set.");

    const address = within(egress).getByLabelText("Proxy address");
    await user.clear(address);
    await user.type(address, "http://proxy.example:3128");

    // The answer has come: no user, so no password field.
    await waitFor(() => {
      expect(within(egress).queryByLabelText("Proxy password")).toBeNull();
    });
    expect(within(egress).queryByText(dropped)).toBeNull();
  });

  it("says so in Chinese", async () => {
    const { user } = await openProxied({ lang: "zh" });
    const egress = section("出口");
    await user.selectOptions(within(egress).getByLabelText("出口"), "direct");
    expect(await within(egress).findByText("保存后会删除这台机器已存的代理密码。")).toBeVisible();
  });

  it("says whether there is one for the proxy saved, and that another account needs its own", async () => {
    const { user } = await openProxied();
    const egress = section("Egress");
    expect(await within(egress).findByText("Stored password: Set.")).toBeVisible();

    const address = within(egress).getByLabelText("Proxy address");
    await user.clear(address);
    await user.type(address, "http://bob@proxy.example:3128");

    expect(within(egress).getByText(/^Another proxy account: enter its password\./)).toBeVisible();
    expect(within(egress).queryByText("Stored password: Set.")).toBeNull();
    // Which says the password stored goes: not twice.
    expect(within(egress).queryByText(dropped)).toBeNull();
  });

  it("says when there is none", async () => {
    await openProxied({ proxyPasswords: {} });
    expect(await within(section("Egress")).findByText("Stored password: Not set.")).toBeVisible();
  });

  it("is deleted by a save that no longer uses a proxy", async () => {
    const { user, fake } = await openProxied({ proxyPasswordsDropped: ["work"] });
    await user.selectOptions(within(section("Egress")).getByLabelText("Egress"), "direct");

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    expect(savedYaml(fake)).toContain("mode: direct");
    expect(fake.proxyPasswords).toEqual({});
  });

  it("left by a save that could not delete it, says how to remove it by hand", async () => {
    const { user, fake } = await openProxied({
      lang: "zh",
      proxyPasswordsDropped: ["work"],
      proxyPasswordsLeft: ["work"],
    });
    await user.selectOptions(within(section("出口")).getByLabelText("出口"), "direct");

    await user.click(screen.getByRole("button", { name: "保存" }));

    const warning = await screen.findByText("已保存，但有一步没有完成");
    const callout = warning.closest("[data-tone]") ?? warning.parentElement;
    expect(callout).toHaveTextContent("proxy/work/");
    expect(fake.saved).toHaveLength(1);
    expect(fake.proxyPasswords).toEqual({ work: "hunter2" });
    expect(screen.getByRole("button", { name: "保存" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "完成" }));

    await screen.findByText("下次启动时生效。");
    expect(screen.queryByRole("tab", { name: "表单" })).toBeNull();
  });
});

describe("the machine's secrets", () => {
  it("says which have a value", async () => {
    await openEditor({
      lang: "zh",
      machineSecrets: { work: { GH_TOKEN: true, FORGOTTEN: false } },
    });
    const secrets = section("机密");
    const row = (name: string) => within(secrets).getByRole("row", { name: new RegExp(name) });
    await waitFor(() => {
      expect(row("GH_TOKEN")).toHaveTextContent("已设置");
    });
    expect(row("FORGOTTEN")).toHaveTextContent("未设置");
  });

  it("says it cannot tell with a cagod too old to, rather than not set", async () => {
    await openEditor({ machineSecrets: { work: { GH_TOKEN: false } }, noSecretStatus: true });
    const secrets = section("Secrets");
    expect(
      await within(secrets).findByText(
        "This version of cagod cannot tell whether a secret is set.",
      ),
    ).toBeVisible();
    expect(secrets).not.toHaveTextContent("Not set");
  });
});

describe("editing the tools", () => {
  it("shows the default tools as a group with one switch", async () => {
    const { user, fake } = await openEditor();
    const tools = section("Tools");
    const defaults = within(tools).getByRole("group", { name: "Default tools" });
    expect(within(defaults).getByText("Node.js and npm")).toBeVisible();
    expect(within(defaults).queryByRole("switch", { name: "node" })).toBeNull();

    // A default tool's version is set on its own.
    await user.selectOptions(within(defaults).getByLabelText("node version"), "22");
    await user.click(within(defaults).getByRole("switch", { name: "Install the default tools" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    const yaml = savedYaml(fake);
    expect(yaml).toContain("defaultTools: false");
    expect(yaml).toContain('tools: [{"node":"22"}]');
  });

  it("brings the tools a chosen one requires, without choosing them", async () => {
    const { user, fake } = await openEditor({
      toolPlan: (s) =>
        s.tools.some((t) => t.name === "claude-code")
          ? { dependencies: [{ name: "node", requiredBy: ["claude-code"] }] }
          : {},
    });
    const tools = section("Tools");
    await user.click(
      within(within(tools).getByRole("group", { name: "Default tools" })).getByRole("switch", {
        name: "Install the default tools",
      }),
    );

    await user.click(within(tools).getByRole("switch", { name: "claude-code" }));

    expect(await within(tools).findByText("Comes with claude-code")).toBeVisible();
    await user.click(
      within(tools).getByRole("switch", { name: "Update claude-code at every start" }),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("They take effect the next time it starts.");
    expect(savedYaml(fake)).toContain('tools: [{"claude-code":{"update":true}}]');
  });
});

describe("editing the locale", () => {
  it("follows the host by default, showing the host's", async () => {
    await openEditor({ hostLocale: { language: "de_DE.UTF-8", timezone: "Europe/Berlin" } });
    const locale = section("Locale");
    expect(within(locale).getByLabelText("Language")).toHaveValue("");
    expect(
      await within(locale).findByPlaceholderText("Follow the host: de_DE.UTF-8"),
    ).toBeVisible();
    expect(within(locale).getByPlaceholderText("Follow the host: Europe/Berlin")).toBeVisible();
  });

  it("says when the host's is not known", async () => {
    await openEditor({ hostLocale: { language: "", timezone: "" } });
    const locale = section("Locale");
    // The language and the time zone both.
    expect(
      await within(locale).findAllByPlaceholderText("Follow the host: the image's default"),
    ).toHaveLength(2);
  });

  it("says Chinese fonts come with the language only without the default tools", async () => {
    const { user, fake } = await openEditor({
      hostLocale: { language: "en_US.UTF-8", timezone: "UTC" },
      toolPlan: fontsWithoutDefaults,
    });
    const locale = section("Locale");
    await user.type(within(locale).getByLabelText("Language"), "ja_JP.UTF-8");
    await user.type(within(locale).getByLabelText("Time zone"), "Asia/Tokyo");

    await user.click(
      within(section("Tools")).getByRole("switch", { name: "Install the default tools" }),
    );

    expect(
      await within(locale).findByText("CJK fonts selected automatically (cjk-fonts)"),
    ).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("They take effect the next time it starts.");
    expect(savedYaml(fake)).toContain("language: ja_JP.UTF-8");
    expect(savedYaml(fake)).toContain("timezone: Asia/Tokyo");
  });

  it("is in Chinese too", async () => {
    const { user } = await openEditor({ lang: "zh", toolPlan: fontsWithoutDefaults });
    const tools = section("工具");
    await user.click(within(tools).getByRole("switch", { name: "安装默认工具" }));
    const locale = section("区域设置");
    await user.type(within(locale).getByLabelText("语言"), "zh_CN.UTF-8");
    expect(await within(locale).findByText("已自动选中中文字体（cjk-fonts）")).toBeVisible();
    expect(section("挂载")).toBeVisible();
    expect(section("端口转发")).toBeVisible();
    expect(section("出口")).toBeVisible();
  });
});
