import { FitAddon } from "@xterm/addon-fit";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal as XTerm, type ITheme } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { useEffect, useLayoutEffect, useRef } from "react";
import s from "./Terminal.module.css";

/** What a terminal shows: the program's output. */
export interface TerminalScreen {
  /** Shows what the program wrote: bytes as they came, or text. */
  write(data: Uint8Array | string): void;
  readonly columns: number;
  readonly rows: number;
}

export interface TerminalProps {
  label: string;
  /** Whether it is the terminal shown: it then fits its box and takes the keys. */
  active: boolean;
  /** Called once, when the screen is ready and fits its box. */
  onReady: (screen: TerminalScreen) => void;
  /** The keys typed, as the terminal encodes them. */
  onInput: (data: string) => void;
  /** Its size in characters changed, as it follows its box. */
  onResize: (columns: number, rows: number) => void;
}

/** Reads a design token: xterm.js wants actual values, not var(). */
function token(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

function theme(): ITheme {
  const ink = token("--term-ink");
  return {
    background: token("--term-bg"),
    foreground: ink,
    cursor: ink,
    cursorAccent: token("--term-bg"),
    selectionBackground: token("--term-selection"),
  };
}

/**
 * A terminal screen (xterm.js), sized to its box in characters. It stays
 * mounted while hidden, keeping what it shows; it fits again when shown.
 */
export function Terminal({ label, active, onReady, onInput, onResize }: TerminalProps) {
  const box = useRef<HTMLDivElement>(null);
  const term = useRef<{ xterm: XTerm; fit: () => void } | null>(null);
  // The latest callbacks, for the terminal made once.
  const handlers = useRef({ onReady, onInput, onResize });
  useLayoutEffect(() => {
    handlers.current = { onReady, onInput, onResize };
  });

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const xterm = new XTerm({
      fontFamily: token("--font-mono"),
      fontSize: Number.parseFloat(token("--term-font-size")) || undefined,
      theme: theme(),
      cursorBlink: true,
      scrollback: 10000,
      allowProposedApi: false,
    });
    const fitAddon = new FitAddon();
    xterm.loadAddon(fitAddon);
    xterm.open(el);
    try {
      const gl = new WebglAddon();
      gl.onContextLoss(() => {
        gl.dispose(); // back to the DOM renderer
      });
      xterm.loadAddon(gl);
    } catch {
      // No WebGL (as on some WebKitGTK): the DOM renderer draws.
    }
    // Only a box with a size can be fitted: a hidden one keeps its size.
    const fit = () => {
      if (el.clientWidth > 0 && el.clientHeight > 0) fitAddon.fit();
    };
    fit();
    term.current = { xterm, fit };
    const subs = [
      xterm.onData((d) => {
        handlers.current.onInput(d);
      }),
      xterm.onResize(({ cols, rows }) => {
        handlers.current.onResize(cols, rows);
      }),
    ];
    const observer = new ResizeObserver(fit);
    observer.observe(el);
    handlers.current.onReady({
      write: (data) => {
        xterm.write(data);
      },
      get columns() {
        return xterm.cols;
      },
      get rows() {
        return xterm.rows;
      },
    });
    return () => {
      observer.disconnect();
      for (const sub of subs) sub.dispose();
      xterm.dispose();
      term.current = null;
    };
  }, []);

  useEffect(() => {
    if (!active || !term.current) return;
    term.current.fit();
    term.current.xterm.focus();
  }, [active]);

  return <div ref={box} className={s.terminal} role="group" aria-label={label} />;
}
