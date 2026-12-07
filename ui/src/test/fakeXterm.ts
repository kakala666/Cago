// xterm.js in tests: jsdom has no canvas and no layout, so the kit's Terminal
// runs on this instead (mocked in setup.ts). It shows what is written as
// text, and turns keys pressed in its input into data, as xterm.js does.
interface Listener<T> {
  (e: T): void;
}

class Emitter<T> {
  private readonly listeners = new Set<Listener<T>>();
  readonly event = (l: Listener<T>) => {
    this.listeners.add(l);
    return {
      dispose: () => {
        this.listeners.delete(l);
      },
    };
  };
  fire(e: T) {
    for (const l of this.listeners) l(e);
  }
}

const keys: Record<string, string> = { Enter: "\r", Backspace: "\x7f", Tab: "\t" };

export class Terminal {
  cols = 80;
  rows = 24;
  private text = "";
  private readonly decoder = new TextDecoder();
  private readonly data = new Emitter<string>();
  private readonly resized = new Emitter<{ cols: number; rows: number }>();
  private screen: HTMLElement | undefined;
  private input: HTMLTextAreaElement | undefined;
  readonly onData = this.data.event;
  readonly onResize = this.resized.event;

  loadAddon() {
    /* addons do nothing here */
  }

  open(parent: HTMLElement) {
    this.screen = document.createElement("pre");
    this.input = document.createElement("textarea");
    this.input.setAttribute("aria-label", "Terminal input");
    this.input.addEventListener("keydown", (e) => {
      const key = keys[e.key] ?? (e.key.length === 1 ? e.key : undefined);
      if (key === undefined) return;
      e.preventDefault();
      this.data.fire(key);
    });
    parent.append(this.screen, this.input);
  }

  write(data: string | Uint8Array) {
    this.text += typeof data === "string" ? data : this.decoder.decode(data, { stream: true });
    if (this.screen) this.screen.textContent = this.text;
  }

  resize(cols: number, rows: number) {
    this.cols = cols;
    this.rows = rows;
    this.resized.fire({ cols, rows });
  }

  focus() {
    this.input?.focus();
  }

  dispose() {
    this.screen?.remove();
    this.input?.remove();
  }
}

export class FitAddon {
  activate() {
    /* nothing to fit in jsdom */
  }
  dispose() {
    /* nothing to release */
  }
  fit() {
    /* jsdom has no layout */
  }
}

export class WebglAddon {
  activate() {
    /* no WebGL in jsdom */
  }
  dispose() {
    /* nothing to release */
  }
  onContextLoss() {
    return {
      dispose() {
        /* never fires */
      },
    };
  }
}
