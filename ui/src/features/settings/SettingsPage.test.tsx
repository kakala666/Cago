import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LanguageChoice, MachineState, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const stopped: MachineRow[] = [
  { name: "oss", state: MachineState.MachineStopped, ports: 0 },
  { name: "scratch", state: MachineState.MachineNotCreated, ports: 0 },
];

const running: MachineRow[] = [
  ...stopped,
  { name: "work", state: MachineState.MachineRunning, ports: 1 },
  { name: "spike", state: MachineState.MachineRunning, ports: 0 },
];

async function mirrorsField() {
  return screen.findByRole("textbox", { name: "Image mirrors" });
}

function storageSection() {
  return screen.getByRole("region", { name: "Storage" });
}

describe("the settings page", () => {
  it("is in the navigation", async () => {
    await renderApp("/settings", { machines: stopped });
    expect(await screen.findByRole("heading", { name: "Settings" })).toBeInTheDocument();
    const link = screen.getByRole("link", { name: "Settings" });
    // Addresses live in the hash, which the memory history of tests does not follow.
    expect(link).toHaveAttribute("href", "#/settings");
    expect(link).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Machines" })).not.toHaveAttribute("aria-current");
  });

  it("changes the image mirrors and saves them", async () => {
    const { user } = await renderApp("/settings", {
      machines: stopped,
      settings: { imageMirrors: ["https://old.example/cago/"], storageDir: "C:\\Users\\me\\.cago" },
    });
    const field = await mirrorsField();
    expect(field).toHaveValue("https://old.example/cago/");
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeDisabled();

    await user.clear(field);
    await user.type(field, "https://a.example/cago/{Enter}https://b.example/");
    await user.click(save);

    expect(await screen.findByText("Saved.")).toBeInTheDocument();
    expect(save).toBeDisabled();
    // What cagod now has, read back.
    expect(field).toHaveValue("https://a.example/cago/\nhttps://b.example/");
  });

  it("shows cagod's objection to a mirror under the field", async () => {
    const { user } = await renderApp("/settings", { machines: stopped });
    const field = await mirrorsField();
    await user.type(field, "https://ok.example/{Enter}ftp://bad.example/");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(field).toHaveAttribute("aria-invalid", "true");
    });
    expect(field).toHaveAccessibleDescription(/ftp:\/\/bad\.example\//);
    expect(screen.queryByText("Saved.")).not.toBeInTheDocument();
  });

  it("shows where the storage is and moves it to a chosen folder", async () => {
    const { user } = await renderApp("/settings", {
      machines: stopped,
      settings: { imageMirrors: [], storageDir: "C:\\Users\\me\\.cago" },
      chosenFolder: "D:\\CagoData",
      moveStorageMs: 100,
    });
    await mirrorsField();
    const section = storageSection();
    expect(section).toHaveTextContent("C:\\Users\\me\\.cago");

    await user.click(within(section).getByRole("button", { name: "Move…" }));

    expect(await within(section).findByText("Moving to D:\\CagoData…")).toBeInTheDocument();
    expect(within(section).getByRole("button", { name: "Move…" })).toBeDisabled();
    expect(await within(section).findByText("Moved to D:\\CagoData.")).toBeInTheDocument();
    expect(within(section).getByText("D:\\CagoData", { selector: "code" })).toBeInTheDocument();
  });

  it("does nothing when no folder is chosen", async () => {
    const { user } = await renderApp("/settings", {
      machines: stopped,
      settings: { imageMirrors: [], storageDir: "C:\\Users\\me\\.cago" },
      chosenFolder: "",
    });
    await mirrorsField();
    await user.click(within(storageSection()).getByRole("button", { name: "Move…" }));
    expect(within(storageSection()).queryByText(/Moving/)).not.toBeInTheDocument();
    expect(storageSection()).toHaveTextContent("C:\\Users\\me\\.cago");
  });

  it("says which machines to stop before moving the storage", async () => {
    await renderApp("/settings", { machines: running });
    await mirrorsField();
    const section = storageSection();
    expect(
      await within(section).findByText("Stop these machines before moving: work, spike"),
    ).toBeInTheDocument();
    expect(within(section).getByRole("button", { name: "Move…" })).toBeDisabled();
  });

  it("saves nothing while cagod is of another version", async () => {
    const { user } = await renderApp("/settings", {
      machines: stopped,
      cagod: { ready: true, mismatch: { ui: "0.2.0", cagod: "0.1.0" } },
      chosenFolder: "D:\\CagoData",
    });
    const field = await mirrorsField();
    await user.type(field, "https://a.example/cago/");

    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(within(storageSection()).getByRole("button", { name: "Move…" })).toBeDisabled();
  });

  it("is in Chinese when the Go side says so", async () => {
    await renderApp("/settings", { machines: running, lang: "zh" });
    expect(await screen.findByRole("textbox", { name: "镜像站" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "存放位置" })).toHaveTextContent(
      "请先停止这些机器再搬迁：work, spike",
    );
  });
});

describe("image mirrors changed elsewhere", () => {
  it("refuses to save over them, keeps the text and saves it after a reload", async () => {
    const { user, fake } = await renderApp("/settings", {
      machines: stopped,
      settings: { imageMirrors: ["https://old.example/cago/"], storageDir: "C:\\Users\\me\\.cago" },
    });
    const field = await mirrorsField();
    await user.clear(field);
    await user.type(field, "https://mine.example/");
    // The CLI, or another window, saves the settings meanwhile.
    fake.editSettings(["https://cli.example/"]);

    await user.click(screen.getByRole("button", { name: "Save" }));

    const notice = await screen.findByRole("alert");
    expect(notice).toHaveTextContent("The settings were changed elsewhere");
    expect(fake.settings().imageMirrors).toEqual(["https://cli.example/"]);
    expect(field).toHaveValue("https://mine.example/");

    await user.click(within(notice).getByRole("button", { name: "Reload" }));
    await waitFor(() => {
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
    expect(field).toHaveValue("https://mine.example/");

    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved.")).toBeInTheDocument();
    expect(fake.settings().imageMirrors).toEqual(["https://mine.example/"]);
  });
});

describe("the UI's language", () => {
  function languages() {
    return screen.findByRole("group", { name: /^(Language|界面语言)$/ });
  }

  it("switches at once, and is kept for the next time", async () => {
    const { user, fake } = await renderApp("/settings", { machines: stopped });
    const group = await languages();
    expect(within(group).getByRole("button", { name: "Follow the system" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );

    await user.click(within(group).getByRole("button", { name: "中文" }));

    // Every text of the UI, not only this page's.
    expect(await screen.findByRole("heading", { name: "全局设置" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "机器" })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe("zh");
    expect(fake.uiPrefs().language).toBe("zh");

    await user.click(within(await languages()).getByRole("button", { name: "跟随系统" }));
    expect(await screen.findByRole("heading", { name: "Settings" })).toBeInTheDocument();
    expect(fake.uiPrefs().language).toBe("system");
  });

  it("opens in the language chosen", async () => {
    await renderApp("/settings", { machines: stopped, langChoice: LanguageChoice.LanguageChinese });
    const group = await languages();
    expect(within(group).getByRole("button", { name: "中文" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.getByRole("heading", { name: "全局设置" })).toBeInTheDocument();
  });

  it("cannot be chosen while CAGO_LANG decides it", async () => {
    await renderApp("/settings", { machines: stopped, langFromEnv: true });
    const group = await languages();
    for (const option of within(group).getAllByRole("button")) {
      expect(option).toBeDisabled();
    }
    expect(
      screen.getByText("The language is set by the environment variable CAGO_LANG."),
    ).toBeInTheDocument();
  });
});
