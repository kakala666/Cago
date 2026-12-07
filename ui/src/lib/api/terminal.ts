// Terminal sessions on Wails' streams: each session is one connection to the
// stream internal/ui serves (ui.TerminalStream), never events
// (docs/ARCHITECTURE.md §10). The frames are internal/ui's (terminal.go): the
// first one opens the session; then each starts with a byte saying what it is.
import { Stream } from "@wailsio/runtime";
import type { TerminalEnd, TerminalHandlers, TerminalSession, TerminalSize } from "./types";

const streamName = "terminal";

const kind = {
  input: "i".charCodeAt(0),
  resize: "r".charCodeAt(0),
  output: "o".charCodeAt(0),
  ended: "e".charCodeAt(0),
};

const encoder = new TextEncoder();
const decoder = new TextDecoder();

function frame(k: number, data: Uint8Array): Uint8Array<ArrayBuffer> {
  const f = new Uint8Array(1 + data.length);
  f[0] = k;
  f.set(data, 1);
  return f;
}

export function openTerminal(
  machine: string,
  size: TerminalSize,
  handlers: TerminalHandlers,
): TerminalSession {
  const socket = Stream(streamName);
  socket.binaryType = "arraybuffer";
  // What is sent before the connection opens waits for it, in order.
  let pending: Uint8Array<ArrayBuffer>[] | null = [];
  let ended = false;
  const send = (data: Uint8Array<ArrayBuffer>) => {
    if (pending) pending.push(data);
    else socket.send(data);
  };
  const end = (e: TerminalEnd) => {
    if (ended) return;
    ended = true;
    handlers.end(e);
  };

  socket.onopen = () => {
    socket.send(encoder.encode(JSON.stringify({ machine, ...size })));
    for (const data of pending ?? []) socket.send(data);
    pending = null;
  };
  socket.onmessage = (ev: MessageEvent) => {
    const data = new Uint8Array(ev.data as ArrayBuffer);
    if (data[0] === kind.output) handlers.output(data.subarray(1));
    else if (data[0] === kind.ended)
      end(JSON.parse(decoder.decode(data.subarray(1))) as TerminalEnd);
  };
  socket.onclose = () => {
    end({ lost: true });
  };

  return {
    input: (keys) => {
      send(frame(kind.input, encoder.encode(keys)));
    },
    resize: (next) => {
      send(frame(kind.resize, encoder.encode(JSON.stringify(next))));
    },
    close: () => {
      ended = true;
      socket.close();
    },
  };
}
