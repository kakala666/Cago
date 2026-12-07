// machine.yaml for the fake Api: just enough of the format to edit a
// Machine's settings as a form or as text. The form's fields are read and
// written; every other top-level field, and whatever the fake cannot read,
// is kept as it is written. The form's lists (mounts, portForwards, tools)
// are written on one line, in YAML's flow style, which JSON is.
//
// The fake checks nothing: cagod's rules are tested in Go. A test that
// needs a refusal arranges it (FakeOptions.failures).
import {
  EgressMode,
  ImageKind,
  type MachineDetail,
  type MachineSettings,
  type MountSettings,
  type PortForwardSettings,
  type ToolSettings,
} from "./types";

/** A machine.yaml text, taken apart: the name, the form's part, the rest. */
interface Parsed {
  name: string;
  settings: MachineSettings;
  /** The other top-level fields, each with the lines under it. */
  rest: string[];
}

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

/** The fields of a block, as key and value. */
function fields(block: string[] | undefined): Record<string, string> {
  return Object.fromEntries(
    (block ?? []).map((l) => {
      const [k, ...v] = l.trim().split(":");
      return [k ?? "", v.join(":").trim()];
    }),
  );
}

/** A list written on one line; undefined if it is not one. */
function list(value: string): unknown[] | undefined {
  if (value === "") return [];
  try {
    const v: unknown = JSON.parse(value);
    if (Array.isArray(v)) return v as unknown[];
  } catch {
    // not one the fake reads
  }
  return undefined;
}

function toolOf(entry: unknown): ToolSettings {
  if (typeof entry === "string") return { name: entry, version: "", update: false };
  const [name, v] = Object.entries((entry ?? {}) as Record<string, unknown>)[0] ?? ["", ""];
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

/** Takes a text apart; what the fake cannot read stays as it is written. */
function parse(text: string): Parsed {
  const top: [string, string][] = [];
  const blocks = new Map<string, string[]>();
  const unread: string[] = [];
  for (const line of text.split("\n")) {
    if (line.trim() === "" || line.trimStart().startsWith("#")) continue;
    const last = top.at(-1);
    if (/^\s/.test(line) && last !== undefined) {
      blocks.get(last[0])?.push(line);
      continue;
    }
    const m = /^([A-Za-z]+):\s*(.*)$/.exec(line);
    if (!m) {
      unread.push(line);
      continue;
    }
    top.push([m[1] ?? "", m[2] ?? ""]);
    blocks.set(m[1] ?? "", []);
  }
  const value = (key: string) => top.find(([k]) => k === key)?.[1] ?? "";
  const lists = new Map<string, unknown[]>();
  for (const key of ["mounts", "portForwards", "tools"]) {
    const l = list(value(key));
    if (l !== undefined) lists.set(key, l);
  }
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
    mounts: (lists.get("mounts") ?? []).map((m) => {
      const o = (m ?? {}) as Partial<MountSettings>;
      return {
        host: o.host ?? "",
        target: o.target ?? "",
        writable: o.writable === true,
        sync: o.sync === true,
      };
    }),
    portForwards: (lists.get("portForwards") ?? []).map((p) => {
      const o = (p ?? {}) as Partial<PortForwardSettings>;
      return { guest: o.guest ?? 0, host: o.host ?? 0, lan: o.lan === true };
    }),
    egress: {
      mode: egressMode(egress.mode),
      proxy: egress.proxy ?? "",
    },
    defaultTools: value("defaultTools") !== "false",
    tools: (lists.get("tools") ?? []).map(toolOf),
    locale: { language: locale.language ?? "", timezone: locale.timezone ?? "" },
    autoStart: value("autoStart") === "true",
    idleStop: value("idleStop"),
  };
  const rest: string[] = [];
  for (const [k, v] of top) {
    const listUnread = ["mounts", "portForwards", "tools"].includes(k) && !lists.has(k);
    if (own.has(k) && !listUnread) continue;
    rest.push(v === "" ? `${k}:` : `${k}: ${v}`, ...(blocks.get(k) ?? []));
  }
  rest.push(...unread);
  return { name: value("name"), settings, rest };
}

/** The form's part of a text. */
export function yamlToSettings(text: string): MachineSettings {
  return parse(text).settings;
}

/** The text with the form's settings written in, the rest kept. */
export function settingsToYaml(text: string, settings: MachineSettings): string {
  const p = parse(text);
  return format(p.name, settings, p.rest);
}

/** The name and the form's part of a text. */
export function parseMachine(text: string): { name: string; settings: MachineSettings } {
  const p = parse(text);
  return { name: p.name, settings: p.settings };
}
