import type { UseQueryResult } from "@tanstack/react-query";
import type { ParseKeys } from "i18next";
import type { ComponentType } from "react";
import type { Control } from "react-hook-form";
import type { EgressSettings, IdentityRow, MachineSettings, SecretStatus } from "../../../lib/api";

/** What every section of the settings form is given. */
export interface EditSectionProps {
  /** The form's control: a section's fields bind to it with Controller. */
  control: Control<MachineSettings>;
  /** The Identities to choose from. */
  identities: IdentityRow[];
  /**
   * The proxy password typed, "" for none: it is kept out of the settings
   * and stored as a secret after they are saved.
   */
  proxyPassword: string;
  onProxyPasswordChange: (password: string) => void;
  /**
   * Which of the Machine's Secrets, and whether its proxy password, have a
   * value; none for a Machine not yet created.
   */
  secretStatus?: UseQueryResult<SecretStatus>;
  /** The Egress saved, whose proxy the password stored is for; direct for none. */
  savedEgress?: EgressSettings;
}

/** A section of the settings form, as the registry lists it. */
export interface MachineEditSection {
  /** Stable: the section index uses it. */
  id: string;
  /** The text key of its title. */
  title: ParseKeys;
  /**
   * The fields it edits, as form paths ("resources", "mounts"): an error
   * about one of them, or about a field inside one, shows in this section.
   */
  fields: readonly string[];
  Component: ComponentType<EditSectionProps>;
}
