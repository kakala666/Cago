import { useState } from "react";
import { Button } from "../Button/Button";
import { CopyIcon, DoneIcon } from "../icons";
import s from "./CommandList.module.css";

export interface Command {
  /** Where it applies, e.g. "Debian, Ubuntu"; may be empty. */
  label: string;
  command: string;
}

export interface CommandListProps {
  /** Names the list for screen readers. */
  label: string;
  commands: readonly Command[];
  /** The copy button's text, and its text once copied. */
  copyLabel: string;
  copiedLabel: string;
  /** Puts a command on the clipboard. */
  onCopy: (command: string) => Promise<void>;
}

/** Commands for the user to run, each with where it applies and a copy button. */
export function CommandList({ label, commands, copyLabel, copiedLabel, onCopy }: CommandListProps) {
  // The index of the command copied last.
  const [copied, setCopied] = useState<number | undefined>(undefined);
  return (
    <ul className={s.list} aria-label={label}>
      {commands.map((c, i) => (
        <li key={i} className={s.item} aria-label={c.label === "" ? undefined : c.label}>
          {c.label !== "" && <span className={s.label}>{c.label}</span>}
          <code className={s.command}>{c.command}</code>
          <Button
            variant="quiet"
            icon={copied === i ? <DoneIcon size="sm" /> : <CopyIcon size="sm" />}
            onClick={() => {
              onCopy(c.command).then(
                () => {
                  setCopied(i);
                },
                () => {
                  // Nothing was copied: the button keeps saying so.
                  setCopied(undefined);
                },
              );
            }}
          >
            {copied === i ? copiedLabel : copyLabel}
          </Button>
        </li>
      ))}
    </ul>
  );
}
