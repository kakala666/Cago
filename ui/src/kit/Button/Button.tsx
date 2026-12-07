import { Button as BaseButton } from "@base-ui/react/button";
import type { ReactNode } from "react";
import { cx } from "../cx";
import s from "./Button.module.css";

export interface ButtonProps {
  children: ReactNode;
  /**
   * primary: the one main action of a view; danger: one that destroys
   * something, as in a confirmation; quiet: no frame until hovered.
   */
  variant?: "default" | "primary" | "danger" | "quiet";
  icon?: ReactNode;
  disabled?: boolean;
  onClick?: () => void;
  type?: "button" | "submit";
}

export function Button({
  children,
  variant = "default",
  icon,
  disabled,
  onClick,
  type = "button",
}: ButtonProps) {
  return (
    <BaseButton
      type={type}
      className={cx(s.button, variant !== "default" && s[variant])}
      disabled={disabled}
      onClick={onClick}
    >
      {icon}
      {children}
    </BaseButton>
  );
}

export interface IconButtonProps {
  /** What it does, for screen readers and as its tooltip. */
  label: string;
  icon: ReactNode;
  disabled?: boolean;
  onClick?: () => void;
}

/** A small frameless button showing only an icon, as beside a value to copy. */
export function IconButton({ label, icon, disabled, onClick }: IconButtonProps) {
  return (
    <BaseButton
      type="button"
      className={s.iconButton}
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
    >
      {icon}
    </BaseButton>
  );
}
