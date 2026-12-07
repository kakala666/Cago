import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  ApiError,
  MachineState,
  type FakeIdentity,
  type FakeOptions,
  type MachineRow,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

// jsdom cannot type into CodeMirror: a text area stands in.
vi.mock("../../kit/YamlEditor/YamlEditor", async () => ({
  YamlEditor: (await import("../../test/fakeYamlEditor")).FakeYamlEditor,
}));

const work: FakeIdentity = {
  name: "work",
  description: "公司账号",
  git: { userName: "kakala666", email: "someone@example.com" },
  ssh: { keys: ["C:/Users/me/.ssh/id_work"], hostAgent: false },
  env: [{ name: "EDITOR", value: "vim" }],
  secrets: ["API_KEY"],
  mounts: [
    {
      host: "C:\\Users\\me\\AppData\\Local\\Cago\\claude",
      target: "/home/cago/.claude",
      writable: true,
      sync: false,
    },
  ],
  provisionScripts: [{ content: "apt-get install -y jq", asRoot: true }],
  startupScripts: [{ content: "echo hello", asRoot: false }],
};

const machines: MachineRow[] = [
  { name: "app", state: MachineState.MachineStopped, identity: "work", ports: 0 },
  { name: "api", state: MachineState.MachineRunning, identity: "work", ports: 0 },
  { name: "solo", state: MachineState.MachineStopped, ports: 0 },
];

async function openIdentities(
  path = "/identities",
  opts: Pick<
    FakeOptions,
    "lang" | "secretValues" | "noSecretStatus" | "identities" | "failures"
  > = {},
) {
  return renderApp(path, {
    machines,
    identities: [work, { name: "spare" }],
    manual: true,
    ...opts,
  });
}

function section(name: string) {
  return screen.getByRole("region", { name });
}

/** Puts value in a text field in one change, rather than key by key. */
function enter(field: HTMLElement, value: string) {
  fireEvent.change(field, { target: { value } });
}

describe("the identity page", () => {
  it("is in the navigation", async () => {
    await openIdentities("/identities/work");
    const nav = await screen.findByRole("navigation", { name: "Navigation" });
    const link = within(nav).getByRole("link", { name: "Identities" });
    expect(link).toHaveAttribute("href", "#/identities");
    expect(link).toHaveAttribute("aria-current", "page");
  });

  it("lists the identities with their descriptions", async () => {
    await openIdentities();
    const list = await screen.findByRole("listbox", { name: "Identities" });
    const rows = within(list).getAllByRole("option");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringContaining("公司账号"),
      expect.stringContaining("spare"),
    ]);
    expect(rows[0]).toHaveTextContent("work");
  });

  it("shows the selected identity", async () => {
    await openIdentities("/identities/work");
    const page = await screen.findByRole("article");
    expect(within(page).getByRole("heading", { level: 2 })).toHaveTextContent("work");
    await within(page).findByRole("region", { name: "Git" });
    expect(section("Git")).toHaveTextContent("kakala666");
    expect(section("Git")).toHaveTextContent("someone@example.com");
    expect(section("SSH")).toHaveTextContent("C:/Users/me/.ssh/id_work");
    expect(section("SSH")).toHaveTextContent("Not forwarded");
    expect(section("Environment variables")).toHaveTextContent("EDITOR");
    expect(section("Environment variables")).toHaveTextContent("vim");
    expect(section("Secrets")).toHaveTextContent("API_KEY");
    expect(section("Mounts")).toHaveTextContent("/home/cago/.claude");
    expect(section("Mounts")).toHaveTextContent("Writable");
    expect(section("Scripts")).toHaveTextContent("apt-get install -y jq");
    expect(section("Scripts")).toHaveTextContent("As root");
    expect(section("Scripts")).toHaveTextContent("echo hello");
    const users = section("Machines using it");
    expect(within(users).getByRole("button", { name: "Open api" })).toBeVisible();
    expect(within(users).getByRole("button", { name: "Open app" })).toBeVisible();
    expect(users).not.toHaveTextContent("solo");
  });

  it("opens a machine using it", async () => {
    const { user, history } = await openIdentities("/identities/work");
    await user.click(await screen.findByRole("button", { name: "Open app" }));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/app");
    });
  });

  it("reads an identity again when it changes elsewhere", async () => {
    const { fake } = await openIdentities("/identities/spare");
    await screen.findByRole("region", { name: "Git" });
    const yaml = fake.identityYaml("spare") ?? "";
    fake.editIdentity("spare", yaml + "git:\n  userName: elsewhere\n");
    await waitFor(() => {
      expect(section("Git")).toHaveTextContent("elsewhere");
    });
  });

  it("is in Chinese too", async () => {
    await openIdentities("/identities/work", { lang: "zh" });
    expect(await screen.findByRole("region", { name: "在用它的机器" })).toBeVisible();
    expect(screen.getByRole("button", { name: "新建身份" })).toBeVisible();
  });
});

describe("creating an identity", () => {
  it("creates it in one step from the form, and shows it", async () => {
    const { user, history } = await openIdentities();
    await user.click(await screen.findByRole("button", { name: "New identity" }));
    const dialog = await screen.findByRole("dialog", { name: "New identity" });
    await user.type(within(dialog).getByLabelText("Name"), "team");
    await user.type(within(dialog).getByLabelText("Description"), "Team account");
    await user.type(within(dialog).getByLabelText("User name"), "me");

    await user.click(within(dialog).getByRole("button", { name: "Create" }));

    await waitFor(() => {
      expect(history.location.pathname).toBe("/identities/team");
    });
    await screen.findByText("Identity team created");
    const page = await screen.findByRole("article");
    expect(within(page).getByRole("heading", { level: 2 })).toHaveTextContent("team");
    await waitFor(() => {
      expect(section("Git")).toHaveTextContent("me");
    });
    expect(screen.getByRole("listbox", { name: "Identities" })).toHaveTextContent("Team account");
  });

  it("says what is wrong with the name", async () => {
    const { user } = await openIdentities("/identities", {
      failures: {
        "identities.create": [new ApiError("already-exists", "work already exists.", "name")],
      },
    });
    await user.click(await screen.findByRole("button", { name: "New identity" }));
    const dialog = await screen.findByRole("dialog", { name: "New identity" });
    await user.type(within(dialog).getByLabelText("Name"), "work");

    await user.click(within(dialog).getByRole("button", { name: "Create" }));

    expect(await within(dialog).findByText("work already exists.")).toBeVisible();
  });

  it("drops cagod's error about a field once that field is changed, and only that field", async () => {
    const { user } = await openIdentities("/identities", {
      failures: {
        "identities.create": [new ApiError("invalid-config", "Not an email.", "git.email")],
      },
    });
    await user.click(await screen.findByRole("button", { name: "New identity" }));
    const dialog = await screen.findByRole("dialog", { name: "New identity" });
    await user.type(within(dialog).getByLabelText("Name"), "team");
    const email = within(dialog).getByLabelText("Email");
    await user.type(email, "me");
    await user.click(within(dialog).getByRole("button", { name: "Create" }));
    expect(await within(dialog).findByText("Not an email.")).toBeVisible();

    // Other fields leave it.
    await user.type(within(dialog).getByLabelText("Name"), "2");
    expect(within(dialog).getByText("Not an email.")).toBeVisible();

    await user.type(email, "@example.com");
    expect(within(dialog).queryByText("Not an email.")).toBeNull();
    expect(email).not.toHaveAttribute("aria-invalid", "true");
  });
});

describe("deleting an identity", () => {
  it("asks first, then deletes it", async () => {
    const { user, history, fake } = await openIdentities("/identities/spare");
    const page = await screen.findByRole("article");
    await user.click(within(page).getByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete the identity spare?",
    });

    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await screen.findByText("Identity spare deleted");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/identities");
    });
    expect(fake.identityYaml("spare")).toBeUndefined();
    expect(screen.getByRole("listbox", { name: "Identities" })).not.toHaveTextContent("spare");
  });

  it("says it cannot while machines use it, and which", async () => {
    const { user, history, fake } = await openIdentities("/identities/work");
    const page = await screen.findByRole("article");
    await within(page).findByRole("region", { name: "Git" });

    await user.click(within(page).getByRole("button", { name: "Delete" }));

    const why = await screen.findByText("work cannot be deleted");
    const callout = why.closest("[data-tone]");
    expect(callout).not.toBeNull();
    expect(callout).toHaveTextContent("These machines use it");
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(fake.identityYaml("work")).toBeDefined();
    await user.click(within(callout as HTMLElement).getByRole("button", { name: "Open api" }));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/api");
    });
  });
});

describe("an identity's secrets", () => {
  it("adds one: the value is only typed, never shown again", async () => {
    const { user, fake } = await openIdentities("/identities/spare");
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await user.click(within(secrets).getByRole("button", { name: "Add secret" }));
    const dialog = await screen.findByRole("dialog", { name: "Add a secret" });
    await user.type(within(dialog).getByLabelText("Name"), "TOKEN");
    const value = within(dialog).getByLabelText("Value");
    expect(value).toHaveAttribute("type", "password");
    await user.type(value, "s3cret-value");

    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await screen.findByText("Secret TOKEN saved");
    expect(fake.secrets()).toEqual({ "identity/spare/TOKEN": "s3cret-value" });
    await waitFor(() => {
      expect(section("Secrets")).toHaveTextContent("TOKEN");
    });
    expect(screen.queryByDisplayValue("s3cret-value")).toBeNull();
    expect(document.body).not.toHaveTextContent("s3cret-value");
    // Adding another starts empty.
    await user.click(within(section("Secrets")).getByRole("button", { name: "Add secret" }));
    const again = await screen.findByRole("dialog", { name: "Add a secret" });
    expect(within(again).getByLabelText("Value")).toHaveValue("");
  });

  it("replaces one's value", async () => {
    const { user, fake } = await openIdentities("/identities/work");
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await user.click(within(secrets).getByRole("button", { name: "Replace the value of API_KEY" }));
    const dialog = await screen.findByRole("dialog", { name: "Replace the value of API_KEY" });
    expect(within(dialog).queryByLabelText("Name")).toBeNull();
    expect(within(dialog).getByLabelText("Value")).toHaveValue("");
    await user.type(within(dialog).getByLabelText("Value"), "new-value");

    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await screen.findByText("Secret API_KEY saved");
    expect(fake.secrets()).toEqual({ "identity/work/API_KEY": "new-value" });
  });

  it("deletes one, asking first", async () => {
    const { user, fake } = await openIdentities("/identities/work");
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await user.click(within(secrets).getByRole("button", { name: "Delete API_KEY" }));
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete the secret API_KEY?",
    });

    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await screen.findByText("Secret API_KEY deleted");
    await waitFor(() => {
      expect(section("Secrets")).toHaveTextContent("No secrets.");
    });
    expect(fake.identityYaml("work")).not.toContain("API_KEY");
  });

  it("says which have a value", async () => {
    await openIdentities("/identities/work", {
      lang: "zh",
      identities: [{ ...work, secrets: ["API_KEY", "FORGOTTEN"] }],
      secretValues: { "identity/work/API_KEY": "v" },
    });
    const secrets = await screen.findByRole("region", { name: "机密" });
    const row = (name: string) => within(secrets).getByRole("row", { name: new RegExp(name) });
    await waitFor(() => {
      expect(row("API_KEY")).toHaveTextContent("已设置");
    });
    expect(row("FORGOTTEN")).toHaveTextContent("未设置");
  });

  it("shows one set once its value is saved", async () => {
    const { user } = await openIdentities("/identities/work", {
      identities: [{ ...work, secrets: ["API_KEY"] }],
    });
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await waitFor(() => {
      expect(within(secrets).getByRole("row", { name: /API_KEY/ })).toHaveTextContent("Not set");
    });
    await user.click(within(secrets).getByRole("button", { name: "Replace the value of API_KEY" }));
    const dialog = await screen.findByRole("dialog", { name: "Replace the value of API_KEY" });
    await user.type(within(dialog).getByLabelText("Value"), "v");

    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await screen.findByText("Secret API_KEY saved");
    await waitFor(() => {
      expect(within(section("Secrets")).getByRole("row", { name: /API_KEY/ })).toHaveTextContent(
        /^API_KEYSet/,
      );
    });
  });

  it("says it cannot tell with a cagod too old to, rather than not set", async () => {
    await openIdentities("/identities/work", { noSecretStatus: true });
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await waitFor(() => {
      expect(within(secrets).getByRole("row", { name: /API_KEY/ })).toHaveTextContent("Unknown");
    });
    expect(secrets).not.toHaveTextContent("Not set");
    expect(secrets).toHaveTextContent("This version of cagod cannot tell whether a secret is set.");
  });

  it("says why one cannot be added", async () => {
    const { user } = await openIdentities("/identities/spare", {
      failures: {
        "identities.setSecret": [
          new ApiError("env-name", 'Invalid environment variable name "not a name".'),
        ],
      },
    });
    const secrets = await screen.findByRole("region", { name: "Secrets" });
    await user.click(within(secrets).getByRole("button", { name: "Add secret" }));
    const dialog = await screen.findByRole("dialog", { name: "Add a secret" });
    await user.type(within(dialog).getByLabelText("Name"), "not a name");
    await user.type(within(dialog).getByLabelText("Value"), "x");

    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    expect(await within(dialog).findByText(/Invalid environment variable name/)).toBeVisible();
  });
});

describe("editing an identity", () => {
  async function openEditor() {
    const r = await openIdentities("/identities/work");
    const page = await screen.findByRole("article");
    await within(page).findByRole("region", { name: "Git" });
    await r.user.click(within(page).getByRole("button", { name: "Edit" }));
    await screen.findByRole("tab", { name: "Form" });
    return { ...r, page };
  }

  it("starts from its settings, in the form", async () => {
    await openEditor();
    expect(screen.getByLabelText("Description")).toHaveValue("公司账号");
    expect(screen.getByLabelText("User name")).toHaveValue("kakala666");
    expect(screen.getByLabelText("Email")).toHaveValue("someone@example.com");
    expect(screen.getByLabelText("Private key 1")).toHaveValue("C:/Users/me/.ssh/id_work");
    expect(screen.getByRole("switch", { name: "Use the host's ssh-agent" })).not.toBeChecked();
  });

  it("saves the form, keeping the rest", async () => {
    const { user, fake } = await openEditor();
    await user.clear(screen.getByLabelText("Email"));
    await user.type(screen.getByLabelText("Email"), "me@example.com");
    await user.click(screen.getByRole("button", { name: "Add key" }));
    await user.click(screen.getByRole("button", { name: "Choose the file of private key 2" }));
    await waitFor(() => {
      expect(screen.getByLabelText("Private key 2")).toHaveValue("C:/Users/me/.ssh/id_ed25519");
    });

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("Machines using it get the changes the next time they start.");
    const saved = fake.identityYaml("work") ?? "";
    expect(saved).toContain("email: me@example.com");
    expect(saved).toContain("- C:/Users/me/.ssh/id_ed25519");
    expect(saved).toContain("- C:/Users/me/.ssh/id_work");
    expect(saved).toContain("EDITOR");
    expect(saved).toContain("secrets: [API_KEY]");
    await waitFor(() => {
      expect(section("Git")).toHaveTextContent("me@example.com");
    });
  });

  it("keeps the form and the YAML in step", async () => {
    const { user } = await openEditor();
    await user.type(screen.getByLabelText("Description"), "!");

    await user.click(screen.getByRole("tab", { name: "YAML" }));
    const text = screen.getByLabelText<HTMLTextAreaElement>("identity.yaml");
    expect(text.value).toContain("description: 公司账号!");
    expect(text.value).toContain("EDITOR");

    fireEvent.change(text, {
      target: { value: text.value.replace("userName: kakala666", "userName: other") },
    });
    await user.click(screen.getByRole("tab", { name: "Form" }));
    expect(screen.getByLabelText("User name")).toHaveValue("other");
    expect(screen.getByLabelText("Description")).toHaveValue("公司账号!");
  });

  it("shows an error about the keys in the SSH section", async () => {
    const { user, fake } = await openEditor();
    await user.click(screen.getByRole("switch", { name: "Use the host's ssh-agent" }));
    fake.fail(
      "identities.save",
      new ApiError("ssh-exclusive", "Use either keys or hostAgent, not both.", "ssh", 6),
    );

    await user.click(screen.getByRole("button", { name: "Save" }));

    const ssh = screen.getByRole("region", { name: "SSH" });
    expect(await within(ssh).findByText(/Use either keys or hostAgent/)).toBeVisible();
  });

  it("shows an error about a key beside it", async () => {
    const { user, fake } = await openEditor();
    await user.clear(screen.getByLabelText("Private key 1"));
    await user.type(screen.getByLabelText("Private key 1"), "id_work");
    fake.fail(
      "identities.save",
      new ApiError("host-path/not-absolute", '"id_work" is not an absolute path.', "ssh.keys[0]"),
    );

    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(screen.getByLabelText("Private key 1")).toHaveAttribute("aria-invalid", "true");
    });
    expect(screen.getByText(/is not an absolute path/)).toBeVisible();
  });

  it("drops a save's error about a key once that key is changed, and only that key", async () => {
    const { user, fake } = await openEditor();
    await user.click(screen.getByRole("button", { name: "Add key" }));
    // Each in one change: typed key by key, the editor renders for each key.
    enter(screen.getByLabelText("Private key 2"), "C:/Users/me/.ssh/id_other");
    enter(screen.getByLabelText("Private key 1"), "id_work");
    fake.fail(
      "identities.save",
      new ApiError("host-path/not-absolute", '"id_work" is not an absolute path.', "ssh.keys[0]"),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText(/is not an absolute path/);

    // Other fields, and the other key, leave it.
    await user.type(screen.getByLabelText("Description"), "!");
    await user.type(screen.getByLabelText("Private key 2"), "2");
    expect(screen.getByText(/is not an absolute path/)).toBeVisible();
    expect(screen.getByLabelText("Private key 1")).toHaveAttribute("aria-invalid", "true");

    enter(screen.getByLabelText("Private key 1"), "C:/Users/me/.ssh/id_work");
    expect(screen.queryByText(/is not an absolute path/)).toBeNull();
    expect(screen.getByLabelText("Private key 1")).not.toHaveAttribute("aria-invalid", "true");
  });

  it("drops a save's error about the YAML once the text is changed", async () => {
    const { user, fake } = await openEditor();
    await user.click(screen.getByRole("tab", { name: "YAML" }));
    const text = screen.getByLabelText<HTMLTextAreaElement>("identity.yaml");
    fireEvent.change(text, { target: { value: `${text.value}\nbogus: 1\n` } });
    fake.fail(
      "identities.save",
      new ApiError("invalid-config", "Unknown field bogus.", "bogus", 20),
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Unknown field bogus.");

    fireEvent.change(text, { target: { value: text.value.replace("bogus: 1\n", "") } });
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("adds a secret while editing, without taking it for a change elsewhere", async () => {
    const { user, fake } = await openEditor();
    await user.type(screen.getByLabelText("Description"), "!");
    const secrets = screen.getByRole("region", { name: "Secrets" });
    await user.click(within(secrets).getByRole("button", { name: "Add secret" }));
    const dialog = await screen.findByRole("dialog", { name: "Add a secret" });
    await user.type(within(dialog).getByLabelText("Name"), "TOKEN");
    await user.type(within(dialog).getByLabelText("Value"), "v");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await screen.findByText("Secret TOKEN saved");
    await waitFor(() => {
      expect(within(section("Secrets")).getByText("TOKEN")).toBeVisible();
    });
    expect(screen.queryByText("This identity was changed elsewhere")).toBeNull();
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("work saved");
    const saved = fake.identityYaml("work") ?? "";
    expect(saved).toContain("description: 公司账号!");
    expect(saved).toContain("secrets: [API_KEY, TOKEN]");
  });

  it("says when it was changed elsewhere", async () => {
    const { fake } = await openEditor();
    fake.editIdentity("work", (fake.identityYaml("work") ?? "") + "\n");
    expect(await screen.findByText("This identity was changed elsewhere")).toBeVisible();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });
});
