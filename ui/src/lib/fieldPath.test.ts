import { describe, expect, it } from "vitest";
import { isWithin, toFormPath, toGoPath } from "./fieldPath";

describe("field paths", () => {
  it.each([
    ["displayName", "displayName"],
    ["resources.disk", "resources.disk"],
    ["imageMirrors[1]", "imageMirrors.1"],
    ["mounts[0].host", "mounts.0.host"],
    ["a[2][3].b", "a.2.3.b"],
  ])("%s is %s in a form, and back", (goPath, formPath) => {
    expect(toFormPath(goPath)).toBe(formPath);
    expect(toGoPath(formPath)).toBe(goPath);
  });

  it("tells a field inside another", () => {
    expect(isWithin("mounts.1.host", "mounts")).toBe(true);
    expect(isWithin("mounts.1.host", "mounts.1")).toBe(true);
    expect(isWithin("imageMirrors.0", "imageMirrors")).toBe(true);
    expect(isWithin("resources", "resources")).toBe(true);
    expect(isWithin("resourcesExtra", "resources")).toBe(false);
    expect(isWithin("resources", "resources.disk")).toBe(false);
  });
});
