import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HostCheckStatus, passingHostChecks, type HostCheck } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const qemuTooOld: HostCheck = {
  name: "qemu",
  title: "QEMU",
  status: HostCheckStatus.HostCheckFailed,
  message: "qemu-system-x86_64 6.2.0 is too old; Cago needs 8.2.0 or later.",
  fixes: [
    { label: "Debian, Ubuntu", command: "sudo apt install qemu-system-x86" },
    { label: "Fedora", command: "sudo dnf install qemu-kvm" },
  ],
};

const kvmOK: HostCheck = {
  name: "kvm",
  title: "KVM",
  status: HostCheckStatus.HostCheckPassed,
  message: "/dev/kvm is usable",
  fixes: [],
};

const virtiofsdWarning: HostCheck = {
  name: "virtiofsd",
  title: "virtiofsd",
  status: HostCheckStatus.HostCheckWarning,
  message: "AppArmor keeps Cago's virtiofsd from starting its sandbox.",
  fixes: [{ label: "AppArmor", command: "sudo cago setup" }],
};

function check(title: string) {
  return screen.getByRole("region", { name: title });
}

describe("the host check page", () => {
  it("shows each check's name, outcome and why", async () => {
    await renderApp("/host-check", { hostChecks: [qemuTooOld, kvmOK, virtiofsdWarning] });
    expect(await screen.findByRole("heading", { name: "Host checks" })).toBeInTheDocument();

    const qemu = check("QEMU");
    expect(qemu).toHaveTextContent("Failed");
    expect(qemu).toHaveTextContent(
      "qemu-system-x86_64 6.2.0 is too old; Cago needs 8.2.0 or later.",
    );
    expect(within(qemu).getByText("sudo apt install qemu-system-x86")).toBeInTheDocument();
    expect(within(qemu).getByText("Debian, Ubuntu")).toBeInTheDocument();
    expect(within(qemu).getByText("sudo dnf install qemu-kvm")).toBeInTheDocument();

    const kvm = check("KVM");
    expect(kvm).toHaveTextContent("Passed");
    expect(kvm).toHaveTextContent("/dev/kvm is usable");
    expect(within(kvm).queryByRole("button", { name: "Copy" })).not.toBeInTheDocument();

    expect(check("virtiofsd")).toHaveTextContent("Warning");
    expect(screen.getByText("Failed: 1, warnings: 1")).toBeInTheDocument();
  });

  it("is in the navigation", async () => {
    await renderApp("/host-check");
    const nav = await screen.findByRole("navigation", { name: "Navigation" });
    const link = within(nav).getByRole("link", { name: "Host checks" });
    expect(link).toHaveAttribute("href", "#/host-check");
    expect(link).toHaveAttribute("aria-current", "page");
  });

  it("copies a fix command", async () => {
    const { user, fake } = await renderApp("/host-check", { hostChecks: [qemuTooOld] });
    await screen.findByRole("heading", { name: "Host checks" });
    const fedora = screen.getByRole("listitem", { name: "Fedora" });

    await user.click(within(fedora).getByRole("button", { name: "Copy" }));

    expect(fake.copied).toEqual(["sudo dnf install qemu-kvm"]);
    expect(await within(fedora).findByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("checks again", async () => {
    const { user, fake } = await renderApp("/host-check", { hostChecks: [qemuTooOld, kvmOK] });
    await screen.findByRole("heading", { name: "Host checks" });
    expect(check("QEMU")).toHaveTextContent("Failed");

    fake.setHostChecks(passingHostChecks());
    await user.click(screen.getByRole("button", { name: "Check again" }));

    await waitFor(() => {
      expect(check("QEMU")).toHaveTextContent("Passed");
    });
    expect(screen.getByText("All checks passed.")).toBeInTheDocument();
  });

  it("says when there is nothing to check", async () => {
    await renderApp("/host-check", { hostChecks: [] });
    expect(
      await screen.findByText("There is nothing to check on this host yet."),
    ).toBeInTheDocument();
  });

  it("is in Chinese, with the Go side's texts", async () => {
    await renderApp("/host-check", {
      lang: "zh",
      hostChecks: [{ ...kvmOK, message: "/dev/kvm 可以使用" }],
    });
    expect(await screen.findByRole("heading", { name: "宿主检查" })).toBeInTheDocument();
    const kvm = check("KVM");
    expect(kvm).toHaveTextContent("通过");
    expect(kvm).toHaveTextContent("/dev/kvm 可以使用");
  });
});
