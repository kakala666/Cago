import { yaml } from "@codemirror/lang-yaml";
import { setDiagnostics } from "@codemirror/lint";
import { EditorState } from "@codemirror/state";
import { EditorView, basicSetup } from "codemirror";
import { useEffect, useRef } from "react";
import s from "./YamlEditor.module.css";

export interface YamlEditorProps {
  /** Names the editor for screen readers. */
  label: string;
  value: string;
  onChange: (value: string) => void;
  /** What is wrong with the text, and on which line (from 1), if known. */
  error?: { message: string; line?: number };
  /** Puts the cursor at the start of this line (from 1) and scrolls to it. */
  focusLine?: number;
  /** The words for an error's line, e.g. "Line 4". */
  lineLabel?: (line: number) => string;
}

const theme = EditorView.theme({
  "&": {
    backgroundColor: "var(--surface-raised)",
    color: "var(--ink)",
    fontSize: "var(--text-sm)",
    minHeight: "var(--editor-min-height)",
  },
  ".cm-scroller": { fontFamily: "var(--font-mono)", lineHeight: "var(--leading-normal)" },
  ".cm-gutters": {
    backgroundColor: "var(--surface-alt)",
    color: "var(--text-faint)",
    borderRight: "var(--border-width) solid var(--hairline-soft)",
  },
  "&.cm-focused": { outline: "var(--focus-width) solid var(--focus-color)" },
});

/** A YAML text editor, with highlighting and line numbers. */
export function YamlEditor({
  label,
  value,
  onChange,
  error,
  focusLine,
  lineLabel,
}: YamlEditorProps) {
  const host = useRef<HTMLDivElement>(null);
  const view = useRef<EditorView | null>(null);
  const changed = useRef(onChange);
  useEffect(() => {
    changed.current = onChange;
  }, [onChange]);

  useEffect(() => {
    if (host.current === null) return;
    const v = new EditorView({
      parent: host.current,
      state: EditorState.create({
        doc: value,
        extensions: [
          basicSetup,
          yaml(),
          theme,
          EditorView.contentAttributes.of({ "aria-label": label }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) changed.current(u.state.doc.toString());
          }),
        ],
      }),
    });
    view.current = v;
    return () => {
      v.destroy();
      view.current = null;
    };
    // The editor is made once; later values are dispatched below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // A value from outside, as when the form's changes are written in.
  useEffect(() => {
    const v = view.current;
    if (v === null || v.state.doc.toString() === value) return;
    v.dispatch({ changes: { from: 0, to: v.state.doc.length, insert: value } });
  }, [value]);

  useEffect(() => {
    const v = view.current;
    if (v === null) return;
    const line = error?.line;
    const diagnostics =
      error && line !== undefined && line >= 1 && line <= v.state.doc.lines
        ? [
            {
              from: v.state.doc.line(line).from,
              to: v.state.doc.line(line).to,
              severity: "error" as const,
              message: error.message,
            },
          ]
        : [];
    v.dispatch(setDiagnostics(v.state, diagnostics));
  }, [error]);

  useEffect(() => {
    const v = view.current;
    if (v === null || focusLine === undefined) return;
    const line = v.state.doc.line(Math.min(Math.max(focusLine, 1), v.state.doc.lines));
    v.dispatch({ selection: { anchor: line.from }, scrollIntoView: true });
    v.focus();
  }, [focusLine]);

  return (
    <div className={s.editor}>
      <div ref={host} className={s.host} data-invalid={error ? "" : undefined} />
      {error && (
        <p className={s.error} role="alert">
          {error.line !== undefined && lineLabel && (
            <span className={s.line}>{lineLabel(error.line)}</span>
          )}
          {error.message}
        </p>
      )}
    </div>
  );
}
