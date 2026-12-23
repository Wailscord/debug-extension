import type { DebugSettings, Report } from "./types";

const DISCORD_EPOCH = 1420070400000n;

export function inspectorSubtitle({ kind, ids }: Pick<Report, "kind" | "ids">): string {
  return `${kind} ${kind === "emoji" || kind === "sticker" ? ids[0] : ids.at(-1)}`;
}

export interface LocalSnowflake {
  id: string;
  unixMs: number;
  workerId: number;
  processId: number;
  increment: number;
}

export function decodeSnowflake(id: string): LocalSnowflake | undefined {
  if (!/^\d{1,20}$/.test(id)) return undefined;
  const v = BigInt(id);
  if (v >= 1n << 64n) return undefined;
  return {
    id,
    unixMs: Number((v >> 22n) + DISCORD_EPOCH),
    workerId: Number((v >> 17n) & 0x1fn),
    processId: Number((v >> 12n) & 0x1fn),
    increment: Number(v & 0xfffn),
  };
}

export function formatAge(ms: number): string {
  const units: [string, number][] = [
    ["y", 365 * 24 * 3600 * 1000],
    ["d", 24 * 3600 * 1000],
    ["h", 3600 * 1000],
    ["m", 60 * 1000],
    ["s", 1000],
  ];
  let rest = Math.abs(ms);
  const parts: string[] = [];
  for (const [name, size] of units) {
    if (rest >= size) {
      parts.push(`${Math.floor(rest / size)}${name}`);
      rest %= size;
    }
    if (parts.length === 2) break;
  }
  return parts.length === 0 ? "0s" : parts.join(" ");
}

const DEFAULT_SETTINGS: DebugSettings = { inline_ids: true, capture_events: false, raw_json_default: false };

export function readSettings(raw: Record<string, unknown>): DebugSettings {
  const bool = (key: keyof DebugSettings) => (typeof raw[key] === "boolean" ? (raw[key] as boolean) : DEFAULT_SETTINGS[key]);
  return { inline_ids: bool("inline_ids"), capture_events: bool("capture_events"), raw_json_default: bool("raw_json_default") };
}

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
