// Whether a Secret has a value, as the UI shows it, from what cagod says.
import type { UseQueryResult } from "@tanstack/react-query";
import type { SecretStatus } from "./api";

/**
 * set or unset; unknown when cagod cannot tell (one too old, or a
 * credential store it cannot reach). Never "unset" for want of an answer.
 */
export type SecretShown = "set" | "unset" | "unknown";

/**
 * How the Secret named name shows, given the status read; undefined while
 * it is being read. A name the status does not list is not declared, so it
 * has no value.
 */
export function secretShown(
  status: UseQueryResult<SecretStatus>,
  name: string,
): SecretShown | undefined {
  return shown(status, (st) => st.secrets.find((s) => s.name === name)?.set ?? false);
}

/** How a Machine's proxy password shows, as secretShown. */
export function proxyPasswordShown(status: UseQueryResult<SecretStatus>): SecretShown | undefined {
  return shown(status, (st) => st.proxyPassword);
}

function shown(
  status: UseQueryResult<SecretStatus>,
  isSet: (st: SecretStatus) => boolean,
): SecretShown | undefined {
  if (status.data === undefined) return status.isError ? "unknown" : undefined;
  if (!status.data.known) return "unknown";
  return isSet(status.data) ? "set" : "unset";
}
