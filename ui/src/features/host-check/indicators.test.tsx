import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HostCheckStatus, passingHostChecks, type HostCheck } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const warning: HostCheck = {
  name: "virtiofsd",
  title: "virtiofsd",
  status: HostCheckStatus.HostCheckWarning,
  message: "AppArmor keeps Cago's virtiofsd from starting its sandbox.",
  fixes: [{ label: "AppArmor", command: "sudo cago setup" }],
};

const failure: HostCheck = {
  name: "kvm",
  title: "KVM",
  status: HostCheckStatus.HostCheckFailed,
  message: "you cannot open /dev/kvm.",
  fixes: [],
};

async function navLink() {
  const nav = await screen.findByRole("navigation", { name: "Navigation" });
  return within(nav).getByRole("link", { name: "Host checks" });
}

function statusBar() {
  return screen.getByRole("contentinfo");
}

describe("the host checks around the UI", () => {
  it("are only a quiet mark when all pass", async () => {
    await renderApp("/machines", { hostChecks: passingHostChecks() });
    const link = await navLink();
    const mark = await within(link).findByRole("img", { name: "All host checks passed" });
    expect(mark).toHaveAttribute("data-tone", "quiet");
    expect(link).toHaveAccessibleDescription("All host checks passed");
    expect(mark).toHaveTextContent("");
    expect(within(statusBar()).getByRole("link", { name: "Host checks passed" })).toHaveAttribute(
      "href",
      "#/host-check",
    );
    expect(screen.queryByRole("button", { name: "View host checks" })).not.toBeInTheDocument();
  });

  it("stand out, with how many, when a check warns", async () => {
    await renderApp("/machines", { hostChecks: [...passingHostChecks(), warning] });
    const link = await navLink();
    const mark = await within(link).findByRole("img", {
      name: "Host checks needing attention: 1",
    });
    expect(mark).toHaveAttribute("data-tone", "warning");
    expect(mark).toHaveTextContent("1");
    expect(
      within(statusBar()).getByRole("link", { name: "Host checks: 1 need attention" }),
    ).toHaveAttribute("href", "#/host-check");
  });

  it("show a notice above the list that leads to the host check page", async () => {
    const { user, history } = await renderApp("/machines", {
      hostChecks: [...passingHostChecks(), warning],
    });
    const open = await screen.findByRole("button", { name: "View host checks" });
    expect(screen.getByText("Some host checks warn")).toBeInTheDocument();

    await user.click(open);

    await waitFor(() => {
      expect(history.location.pathname).toBe("/host-check");
    });
    expect(await screen.findByRole("heading", { name: "Host checks" })).toBeInTheDocument();
    // The page itself says it all.
    expect(screen.queryByRole("button", { name: "View host checks" })).not.toBeInTheDocument();
  });

  it("say machines cannot run when a check fails", async () => {
    await renderApp("/settings", { hostChecks: [failure, warning] });
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Machines cannot run on this host");
    expect(alert).toHaveTextContent("Failed checks: 1, warnings: 1.");
    const mark = within(await navLink()).getByRole("img", {
      name: "Host checks needing attention: 2",
    });
    expect(mark).toHaveAttribute("data-tone", "error");
    expect(mark).toHaveTextContent("2");
  });

  it("go quiet once the problem is fixed and checked again", async () => {
    const { user, fake } = await renderApp("/host-check", {
      hostChecks: [...passingHostChecks(), warning],
    });
    await within(await navLink()).findByRole("img", { name: "Host checks needing attention: 1" });

    fake.setHostChecks(passingHostChecks());
    await user.click(screen.getByRole("button", { name: "Check again" }));

    const mark = await within(await navLink()).findByRole("img", {
      name: "All host checks passed",
    });
    expect(mark).toHaveAttribute("data-tone", "quiet");
  });

  it("are in Chinese", async () => {
    await renderApp("/machines", { lang: "zh", hostChecks: [warning] });
    expect(await screen.findByRole("button", { name: "查看宿主检查" })).toBeInTheDocument();
    expect(screen.getByText("部分宿主检查有警告")).toBeInTheDocument();
    expect(
      within(statusBar()).getByRole("link", { name: "宿主检查：1 项需要处理" }),
    ).toBeInTheDocument();
  });
});
