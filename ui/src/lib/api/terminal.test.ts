// The terminal sessions' frames, as internal/ui reads and writes them
// (internal/ui/terminal.go), over a stand-in for Wails' Stream.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { openTerminal } from "./terminal";
import type { TerminalEnd } from "./types";

class FakeSocket {
  static last: FakeSocket | undefined;
  readyState = 0;
  binaryType = "blob";
  sent: string[] = [];
  closed = false;
  onopen: (() => void) | null = null;
  onmessage: ((ev: { data: ArrayBuffer }) => void) | null = null;
  onclose: (() => void) | null = null;

  constructor(readonly name: string) {
    FakeSocket.last = this;
  }
  send(data: Uint8Array) {
    if (this.readyState !== 1) throw new Error("not open");
    this.sent.push(new TextDecoder().decode(data));
  }
  close() {
    this.closed = true;
  }
  // As Go does.
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  receive(frame: string) {
    this.onmessage?.({ data: new TextEncoder().encode(frame).buffer });
  }
  goes() {
    this.onclose?.();
  }
}

vi.mock("@wailsio/runtime", () => ({ Stream: (name: string) => new FakeSocket(name) }));

function socket(): FakeSocket {
  if (!FakeSocket.last) throw new Error("no stream opened");
  return FakeSocket.last;
}

describe("a terminal session on a Wails stream", () => {
  let output: string[];
  let ends: TerminalEnd[];
  const handlers = {
    output: (d: Uint8Array | string) =>
      output.push(typeof d === "string" ? d : new TextDecoder().decode(d)),
    end: (e: TerminalEnd) => ends.push(e),
  };
  beforeEach(() => {
    output = [];
    ends = [];
    FakeSocket.last = undefined;
  });

  it("opens with the machine and size, then sends keys and sizes, in order", () => {
    const s = openTerminal("work", { columns: 120, rows: 40 }, handlers);
    expect(socket().name).toBe("terminal");
    expect(socket().binaryType).toBe("arraybuffer");
    // Before the stream opens: kept for it.
    s.input("ls");
    socket().open();
    s.resize({ columns: 100, rows: 30 });
    s.input("\r");
    expect(socket().sent).toEqual([
      '{"machine":"work","columns":120,"rows":40}',
      "ils",
      'r{"columns":100,"rows":30}',
      "i\r",
    ]);
  });

  it("passes on the output and the end, once", () => {
    openTerminal("work", { columns: 80, rows: 24 }, handlers);
    socket().open();
    socket().receive("ohello");
    socket().receive('e{"exitCode":3}');
    socket().goes();
    expect(output).toEqual(["hello"]);
    expect(ends).toEqual([{ exitCode: 3 }]);
  });

  it("says the session was lost when the stream goes without an end", () => {
    openTerminal("work", { columns: 80, rows: 24 }, handlers);
    socket().open();
    socket().goes();
    expect(ends).toEqual([{ lost: true }]);
  });

  it("closes the stream when closed, without an end", () => {
    const s = openTerminal("work", { columns: 80, rows: 24 }, handlers);
    socket().open();
    s.close();
    socket().goes();
    expect(socket().closed).toBe(true);
    expect(ends).toEqual([]);
  });
});
