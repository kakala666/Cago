// machine.yaml for the fake Api: just enough of the format to edit a
// Machine's settings as a form or as text, as internal/ui and cagod do. The
// form's fields are read and written; every other top-level field is kept as
// it is written. The form's lists (mounts, portForwards, tools) are written
// on one line, in YAML's flow style, which JSON is.
import {
  EgressMode,
  ImageKind,
  type MachineDetail,
  type MachineSettings,
  type MountSettings,
  type PortForwardSettings,
  type ToolSettings,
} from "./types";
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
const languagePattern = /^([a-z]{2,3}_[A-Z]{2}|C)\.UTF-8$/;
const timezonePattern = /^[A-Za-z][A-Za-z0-9_+-]*(\/[A-Za-z][A-Za-z0-9_+-]*)*$/;
const guestHome = "/home/cago";

/** The fields the form covers, as written in the text. */
const own = new Set([
  "apiVersion",
  "kind",
  "name",
  "displayName",
  "identity",
  "resources",
  "mounts",
  "portForwards",
  "egress",
  "defaultTools",
  "tools",
  "locale",
  "autoStart",
  "idleStop",
]);

/** The configuration of a Machine with these details, as cagod would write it. */
export function configOf(
  d: MachineDetail,
  extra: { autoStart?: boolean; idleStop?: string } = {},
): string {
  const rest: string[] = [];
  if (d.image === ImageKind.ImageMinimal) rest.push("image: minimal");
  return format(
    d.name,
    {
      displayName: d.display ?? "",
      identity: d.identity ?? "",
      resources: { ...d.resources },
      mounts: d.mounts
        .filter((m) => !m.fromIdentity)
        .map((m) => ({
          host: m.host.replaceAll("\\", "/"),
          target: m.target,
          writable: m.writable,
          sync: m.sync,
        })),
      portForwards: d.ports
        .filter((p) => p.rule)
        .map((p) => ({ guest: p.guestPort, host: 0, lan: p.lan })),
      egress: { mode: d.egress.mode, proxy: d.egress.proxy ?? "" },
      defaultTools: d.defaultTools,
      tools: d.tools.map((t) => ({ name: t.name, version: t.version ?? "", update: false })),
      locale: { language: "", timezone: "" },
      autoStart: extra.autoStart ?? false,
      idleStop: extra.idleStop ?? "",
    },
    rest,
  );
}

/** Drops a record's empty values, as cagod writes the file. */
function compact(v: Record<string, unknown>): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(v).filter(([, x]) => x !== "" && x !== 0 && x !== false),
  );
}

/** A tool as machine.yaml writes it: "bun", {"node": "22"} or {"codex": {...}}. */
function toolEntry(t: ToolSettings): unknown {
  if (t.update) return { [t.name]: compact({ version: t.version, update: true }) };
  return t.version === "" ? t.name : { [t.name]: t.version };
}

function format(name: string, s: MachineSettings, rest: string[]): string {
  const lines = ["apiVersion: cago/v1", "kind: Machine", `name: ${name}`];
  if (s.displayName !== "") lines.push(`displayName: ${s.displayName}`);
  if (s.identity !== "") lines.push(`identity: ${s.identity}`);
  lines.push("resources:");
  lines.push(`  cpus: ${String(s.resources.cpus)}`);
  if (s.resources.memory !== "") lines.push(`  memory: ${s.resources.memory}`);
  if (s.resources.disk !== "") lines.push(`  disk: ${s.resources.disk}`);
  lines.push("egress:", `  mode: ${s.egress.mode || EgressMode.EgressDirect}`);
  if (s.egress.proxy !== "") lines.push(`  proxy: ${s.egress.proxy}`);
  if (s.portForwards.length > 0) {
    lines.push(`portForwards: ${JSON.stringify(s.portForwards.map((p) => compact({ ...p })))}`);
  }
  if (s.locale.language !== "" || s.locale.timezone !== "") {
    lines.push("locale:");
    if (s.locale.language !== "") lines.push(`  language: ${s.locale.language}`);
    if (s.locale.timezone !== "") lines.push(`  timezone: ${s.locale.timezone}`);
  }
  if (!s.defaultTools) lines.push("defaultTools: false");
  if (s.tools.length > 0) lines.push(`tools: ${JSON.stringify(s.tools.map(toolEntry))}`);
  if (s.mounts.length > 0) {
    lines.push(`mounts: ${JSON.stringify(s.mounts.map((m) => compact({ ...m })))}`);
  }
  lines.push(...rest);
  if (s.autoStart) lines.push("autoStart: true");
  if (s.idleStop !== "") lines.push(`idleStop: ${s.idleStop}`);
  return lines.join("\n") + "\n";
}

/** A configuration error, with cagod's reason code (config.Reason). */
function invalid(code: string, message: string, field: string, text?: string): ApiError {
  return new ApiError(
    code,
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

/** The fields of a block, as key and value. */
function fields(block: string[] | undefined): Record<string, string> {
  return Object.fromEntries(
    (block ?? []).map((l) => {
      const [k, ...v] = l.trim().split(":");
      return [k ?? "", v.join(":").trim()];
    }),
  );
}

/** A list written on one line; [] if it is not written. */
function list(value: string, line: number | undefined): unknown[] {
  if (value === "") return [];
  try {
    const v: unknown = JSON.parse(value);
    if (Array.isArray(v)) return v;
  } catch {
    // reported below
  }
  throw syntax((line ?? 1) - 1);
}

function toolOf(entry: unknown): ToolSettings {
  if (typeof entry === "string") return { name: entry, version: "", update: false };
  const [name, v] = Object.entries(entry as Record<string, unknown>)[0] ?? ["", ""];
  if (typeof v === "object" && v !== null) {
    const o = v as { version?: unknown; update?: unknown };
    return { name, version: scalar(o.version), update: o.update === true };
  }
  return { name, version: scalar(v), update: false };
}

/** A version as written: a string or a number; "" for anything else. */
function scalar(v: unknown): string {
  return typeof v === "string" || typeof v === "number" ? String(v) : "";
}

function egressMode(s: string | undefined): EgressMode {
  return (
    Object.values(EgressMode).find((m) => {
      const value: string = m;
      return value === s;
    }) ?? EgressMode.EgressDirect
  );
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
  const lineNo = (key: string) => {
    const at = top.find(([k]) => k === key)?.[2];
    return at === undefined ? undefined : at + 1;
  };
  const resources = fields(blocks.get("resources"));
  const egress = fields(blocks.get("egress"));
  const locale = fields(blocks.get("locale"));
  const settings: MachineSettings = {
    displayName: value("displayName"),
    identity: value("identity"),
    resources: {
      cpus: Number(resources.cpus ?? "4"),
      memory: resources.memory ?? "4GiB",
      disk: resources.disk ?? "100GiB",
    },
    mounts: list(value("mounts"), lineNo("mounts")).map((m) => {
      const o = m as Partial<MountSettings>;
      return {
        host: o.host ?? "",
        target: o.target ?? "",
        writable: o.writable === true,
        sync: o.sync === true,
      };
    }),
    portForwards: list(value("portForwards"), lineNo("portForwards")).map((p) => {
      const o = p as Partial<PortForwardSettings>;
      return { guest: o.guest ?? 0, host: o.host ?? 0, lan: o.lan === true };
    }),
    egress: {
      mode: egressMode(egress.mode),
      proxy: egress.proxy ?? "",
    },
    defaultTools: value("defaultTools") !== "false",
    tools: list(value("tools"), lineNo("tools")).map(toolOf),
    locale: { language: locale.language ?? "", timezone: locale.timezone ?? "" },
    autoStart: value("autoStart") === "true",
    idleStop: value("idleStop"),
  };
  check(settings, text);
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

function validPort(n: number): boolean {
  return Number.isInteger(n) && n >= 1 && n <= 65535;
}

/** Checks the form's fields as cagod would. */
function check(s: MachineSettings, text?: string) {
  if (!Number.isInteger(s.resources.cpus) || s.resources.cpus < 1) {
    throw invalid(
      "resources/cpus",
      "invalid resources: at least 1 CPU is required",
      "resources.cpus",
      text,
    );
  }
  for (const k of ["memory", "disk"] as const) {
    const v = s.resources[k];
    if (v !== "" && !sizePattern.test(v)) {
      throw invalid(
        "size",
        `resources.${k}: invalid size "${v}", e.g. 8GiB`,
        `resources.${k}`,
        text,
      );
    }
  }
  s.mounts.forEach((m, i) => {
    if (m.host.trim() === "") {
      throw invalid(
        "host-path/empty",
        `mounts[${String(i)}].host: a host directory is required`,
        `mounts[${String(i)}].host`,
        text,
      );
    }
    if (!m.target.startsWith("/")) {
      throw invalid(
        "guest-path/not-absolute",
        `mounts[${String(i)}].target: invalid guest path "${m.target}": it must be absolute`,
        `mounts[${String(i)}].target`,
        text,
      );
    }
  });
  s.portForwards.forEach((p, i) => {
    if (!validPort(p.guest)) {
      throw invalid(
        "port",
        `portForwards[${String(i)}].guest: invalid port ${String(p.guest)}`,
        `portForwards[${String(i)}].guest`,
        text,
      );
    }
    if (p.host !== 0 && !validPort(p.host)) {
      throw invalid(
        "port",
        `portForwards[${String(i)}].host: invalid port ${String(p.host)}`,
        `portForwards[${String(i)}].host`,
        text,
      );
    }
  });
  const proxy = s.egress.mode === EgressMode.EgressProxy;
  if (proxy && s.egress.proxy === "") {
    throw invalid(
      "egress/proxy-required",
      'egress.proxy: mode "proxy" requires a proxy',
      "egress.proxy",
      text,
    );
  }
  if (!proxy && s.egress.proxy !== "") {
    throw invalid(
      "egress/proxy-not-allowed",
      'egress.proxy: a proxy is only allowed with mode "proxy"',
      "egress.proxy",
      text,
    );
  }
  if (proxy && /\/\/[^/@]*:[^/@]*@/.test(s.egress.proxy)) {
    throw invalid(
      "proxy/password-in-file",
      "egress.proxy: the proxy password must not be written in the file; store it as a secret",
      "egress.proxy",
      text,
    );
  }
  if (s.locale.language !== "" && !languagePattern.test(s.locale.language)) {
    throw invalid(
      "locale/language",
      `locale.language: invalid language "${s.locale.language}"`,
      "locale.language",
      text,
    );
  }
  if (s.locale.timezone !== "" && !timezonePattern.test(s.locale.timezone)) {
    throw invalid(
      "locale/timezone",
      `locale.timezone: invalid timezone "${s.locale.timezone}"`,
      "locale.timezone",
      text,
    );
  }
  if (s.idleStop !== "" && !durationPattern.test(s.idleStop)) {
    throw invalid(
      "idle-stop",
      `idleStop: invalid duration "${s.idleStop}", e.g. 30m or 2h`,
      "idleStop",
      text,
    );
  }
}

/**
 * Checks the whole Machine as cagod does after reading it: a synced Mount
 * may not cover the home directory. cagod does not say which field.
 */
function checkMachine(s: MachineSettings) {
  for (const m of s.mounts) {
    const target = m.target.replace(/\/+$/, "") || "/";
    const covers = target === "/" || guestHome === target || guestHome.startsWith(`${target}/`);
    if (m.sync && covers) {
      throw new ApiError(
        "sync-mount",
        `Invalid configuration: mount ${m.target} cannot sync: it covers the home directory, which starting a sync would empty`,
      );
    }
  }
}

/** The form's part of a text. */
export function yamlToSettings(text: string): MachineSettings {
  const s = parse(text).settings;
  checkMachine(s);
  return s;
}

/** The text with the form's settings written in, the rest kept. */
export function settingsToYaml(text: string, settings: MachineSettings): string {
  const p = parse(text);
  check(settings);
  checkMachine(settings);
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
  checkMachine(s);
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
  checkMachine(s);
  if (s.identity !== "" && !identities.includes(s.identity)) {
    throw new ApiError(
      "not-found",
      `Identity ${s.identity} does not exist.`,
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
