import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

afterEach(cleanup);

// jsdom lacks these; components may call them.
Element.prototype.scrollIntoView = function scrollIntoView() {
  /* nothing to scroll in jsdom */
};
window.scrollTo = function scrollTo() {
  /* the router restores scrolling; nothing to scroll in jsdom */
};

// jsdom cannot run xterm.js: the kit's Terminal runs on a stand-in.
vi.mock("@xterm/xterm", () => import("./fakeXterm"));
vi.mock("@xterm/addon-fit", () => import("./fakeXterm"));
vi.mock("@xterm/addon-webgl", () => import("./fakeXterm"));

window.ResizeObserver = class ResizeObserver {
  observe() {
    /* jsdom has no layout: sizes never change */
  }
  unobserve() {
    /* nothing observed */
  }
  disconnect() {
    /* nothing observed */
  }
};
