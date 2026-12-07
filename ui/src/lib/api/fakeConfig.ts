// machine.yaml for the fake Api: just enough of the format to edit a
// Machine's settings as a form or as text, as internal/ui and cagod do. The
// form's fields are read and written; every other top-level field is kept as
// it is written.
import { EgressMode, ImageKind, type MachineDetail, type MachineSettings } from "./types";
import { ApiError } from "./types";

/** A machine.yaml text, taken apart: the name, the form's part, the rest. */
interface Parsed {
  name: string;
  settings: MachineSettings;
  /** The other top-level fields, each with the lines under it. */
  rest: string[];
}

const sizePattern = /^\d+(MiB|GiB|TiB)$/;
const durationPattern = /^\d+(m|h)$/;

/** The configuration of a Machine with these details, as cagod would write it. */
export function configOf(
  d: MachineDetail,
  extra: { autoStart?: boolean; idleStop?: string } = {},
): string {
  const rest: string[] = [];
  if (d.image === ImageKind.ImageMinimal) rest.push("image: minimal");
  rest.push("egress:", `  mode: ${d.egress.mode}`);
  if (d.egress.mode === EgressMode.EgressProxy && d.egress.proxy) {
    rest.push(`  proxy: ${d.egress.proxy}`);
  }
  const own = d.mounts.filter((m) => !m.fromIdentity);
  if (own.length > 0) {
    rest.push("mounts:");
    for (const m of own) {
      rest.push(`  - host: ${m.host.replaceAll("\\", "/")}`, `    target: ${m.target}`);
      if (m.writable) rest.push("    writable: true");
      if (m.sync) rest.push("    sync: true");
    }
  }
  return format(
    d.name,
    {
      displayName: d.display ?? "",
      identity: d.identity ?? "",
      resources: { ...d.resources },
      autoStart: extra.autoStart ?? false,
      idleStop: extra.idleStop ?? "",
    },
    rest,
  );
}

function format(name: string, s: MachineSettings, rest: string[]): string {
  const lines = ["apiVersion: cago/v1", "kind: Machine", `name: ${name}`];
  if (s.displayName !== "") lines.push(`displayName: ${s.displayName}`);
  if (s.identity !== "") lines.push(`identity: ${s.identity}`);
  lines.push("resources:");
  lines.push(`  cpus: ${String(s.resources.cpus)}`);
  if (s.resources.memory !== "") lines.push(`  memory: ${s.resources.memory}`);
  if (s.resources.disk !== "") lines.push(`  disk: ${s.resources.disk}`);
  lines.push(...rest);
  if (s.autoStart) lines.push("autoStart: true");
  if (s.idleStop !== "") lines.push(`idleStop: ${s.idleStop}`);
  return lines.join("\n") + "\n";
}

function invalid(message: string, field: string, text?: string): ApiError {
  return new ApiError(
    "invalid-config",
    `Invalid configuration: ${message}`,
    field,
    text === undefined ? undefined : lineOf(text, field),
  );
}

/** The line of a field in text, or of the nearest parent written; undefined if none. */
export function lineOf(text: string, field: string): number | undefined {
  const lines = text.split("\n");
  const [top, sub] = field.replace(/\[\d+\]/g, "").split(".");
  const at = lines.findIndex((l) => l.startsWith(`${top ?? ""}:`));
  if (at < 0) return undefined;
  if (sub !== undefined) {
    for (let i = at + 1; i < lines.length && /^\s/.test(lines[i] ?? ""); i++) {
      if ((lines[i] ?? "").trim().startsWith(`${sub}:`)) return i + 1;
    }
  }
  return at + 1;
}

/** Takes a text apart, failing as cagod would on what is not valid. */
function parse(text: string): Parsed {
  const lines = text.split("\n");
  const top: [string, string, number][] = []; // key, value, line index
  const blocks = new Map<string, string[]>();
  lines.forEach((line, i) => {
    if (line.trim() === "" || line.trimStart().startsWith("#")) return;
    const opened = (line.match(/\[/g) ?? []).length;
    const closed = (line.match(/\]/g) ?? []).length;
    if (opened !== closed) {
      throw new ApiError(
        "config-syntax",
        `Invalid configuration: invalid configuration file: [${String(i + 1)}:1] sequence end token ']' not found`,
        undefined,
        i + 1,
      );
    }
    if (/^\s/.test(line)) {
      const last = top.at(-1);
      if (!last) throw syntax(i);
      blocks.get(last[0])?.push(line);
      return;
    }
    const m = /^([A-Za-z]+):\s*(.*)$/.exec(line);
    if (!m) throw syntax(i);
    top.push([m[1] ?? "", m[2] ?? "", i]);
    blocks.set(m[1] ?? "", []);
  });
  const value = (key: string) => top.find(([k]) => k === key)?.[1] ?? "";
  const resources = Object.fromEntries(
    (blocks.get("resources") ?? []).map((l) => {
      const [k, ...v] = l.trim().split(":");
      return [k ?? "", v.join(":").trim()];
    }),
  );
  const settings: MachineSettings = {
    displayName: value("displayName"),
    identity: value("identity"),
    resources: {
      cpus: Number(resources.cpus ?? "4"),
      memory: resources.memory ?? "4GiB",
      disk: resources.disk ?? "100GiB",
    },
    autoStart: value("autoStart") === "true",
    idleStop: value("idleStop"),
  };
  check(settings, text);
  const own = new Set([
    "apiVersion",
    "kind",
    "name",
    "displayName",
    "identity",
    "resources",
    "autoStart",
    "idleStop",
  ]);
  const rest: string[] = [];
  for (const [k, v] of top) {
    if (own.has(k)) continue;
    rest.push(v === "" ? `${k}:` : `${k}: ${v}`, ...(blocks.get(k) ?? []));
  }
  return { name: value("name"), settings, rest };
}

function syntax(i: number): ApiError {
  return new ApiError(
    "config-syntax",
    `Invalid configuration: invalid configuration file: [${String(i + 1)}:1] unexpected key name`,
    undefined,
    i + 1,
  );
}

/** Checks the form's fields as cagod would. */
function check(s: MachineSettings, text?: string) {
  if (!Number.isInteger(s.resources.cpus) || s.resources.cpus < 1) {
    throw invalid("invalid resources: at least 1 CPU is required", "resources.cpus", text);
  }
  for (const k of ["memory", "disk"] as const) {
    const v = s.resources[k];
    if (v !== "" && !sizePattern.test(v)) {
      throw invalid(`resources.${k}: invalid size "${v}", e.g. 8GiB`, `resources.${k}`, text);
    }
  }
  if (s.idleStop !== "" && !durationPattern.test(s.idleStop)) {
    throw invalid(`idleStop: invalid duration "${s.idleStop}", e.g. 30m or 2h`, "idleStop", text);
  }
}

/** The form's part of a text. */
export function yamlToSettings(text: string): MachineSettings {
  return parse(text).settings;
}

/** The text with the form's settings written in, the rest kept. */
export function settingsToYaml(text: string, settings: MachineSettings): string {
  const p = parse(text);
  check(settings);
  return format(p.name, settings, p.rest);
}

/** The name and settings of a text to save, failing as cagod would. */
export function toSave(
  name: string,
  text: string,
  saved: MachineSettings,
  identities: string[],
): MachineSettings {
  const p = parse(text);
  if (p.name !== name) {
    throw new ApiError(
      "machine-renamed",
      `This is the configuration of ${name}: its name cannot change here`,
      "name",
      lineOf(text, "name"),
    );
  }
  const s = p.settings;
  if (s.identity !== "" && !identities.includes(s.identity)) {
    throw new ApiError(
      "not-found",
      `Identity ${s.identity} does not exist.`,
      "identity",
      lineOf(text, "identity"),
    );
  }
  if (bytes(s.resources.disk) < bytes(saved.resources.disk)) {
    throw new ApiError(
      "resources",
      `Invalid configuration: invalid resources: the disk can only grow (from ${saved.resources.disk}, not down to ${s.resources.disk})`,
      "resources.disk",
      lineOf(text, "resources.disk"),
    );
  }
  return s;
}

/**
 * A new Machine's configuration, checked as cagod checks one to create:
 * the Machine it names, which must be new, and the form's part of it.
 */
export function toCreate(
  text: string,
  machines: string[],
  identities: string[],
): { name: string; settings: MachineSettings } {
  const p = parse(text);
  if (machines.includes(p.name)) {
    throw new ApiError("already-exists", `${p.name} already exists.`);
  }
  const s = p.settings;
  if (s.identity !== "" && !identities.includes(s.identity)) {
    throw new ApiError(
      "not-found",
      `${s.identity} does not exist.`,
      "identity",
      lineOf(text, "identity"),
    );
  }
  return { name: p.name, settings: s };
}

function bytes(size: string): number {
  const m = /^(\d+)(MiB|GiB|TiB)$/.exec(size);
  if (!m) return 0;
  const unit = { MiB: 2 ** 20, GiB: 2 ** 30, TiB: 2 ** 40 }[m[2] as "MiB" | "GiB" | "TiB"];
  return Number(m[1]) * unit;
}
