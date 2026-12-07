import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

afterEach(cleanup);

// jsdom lacks these; components may call them.
Element.prototype.scrollIntoView = function scrollIntoView() {
  /* nothing to scroll in jsdom */
};
window.scrollTo = function scrollTo() {
  /* the router restores scrolling; nothing to scroll in jsdom */
};
