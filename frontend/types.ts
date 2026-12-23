export type InspectKind = "user" | "guild" | "channel" | "application" | "message" | "attachment" | "member" | "role" | "emoji" | "sticker" | "sound" | "event" | "stage";

export interface SnowflakeInfo {
  id: string;
  timestamp: string;
  unixMs: number;
  workerId: number;
  processId: number;
  increment: number;
  binary: string;
}

export interface SnowflakeField extends SnowflakeInfo {
  path: string;
}

export interface Flag {
  bit: number;
  value: string;
  name: string;
  label?: string;
  source?: "client" | "docs";
}

export interface FlagField {
  path?: string;
  table: string;
  value: string;
  flags: Flag[];
  unknown?: string;
}

export interface PermissionField {
  path: string;
  value: string;
  names: string[];
}

export interface PermStep {
  kind: string;
  label: string;
  id?: string;
  allow?: string;
  deny?: string;
  granted: string[];
  removed: string[];
  result: string;
}

export interface PermRow {
  bit: number;
  name: string;
  allowed: boolean;
  decidedBy?: string;
}

export interface Breakdown {
  guildId: string;
  channelId?: string;
  parentId?: string;
  userId: string;
  currentUser: boolean;
  owner: boolean;
  administrator: boolean;
  timedOut: boolean;
  timeoutUntil?: string;
  quarantined: boolean;
  pending: boolean;
  guest: boolean;
  mfaRequired: boolean;
  memberCached: boolean;
  missingRoles?: string[];
  notes?: string[];
  steps: PermStep[];
  value: string;
  names: string[];
  rows: PermRow[];
  cached?: string;
  cachedMatches?: boolean;
}

export type FactKind = "text" | "time" | "duration" | "url" | "markup" | "link";

export interface Fact {
  key: string;
  label: string;
  value: string;
  kind: FactKind;
  ms?: number;
}

export interface HiddenField {
  field: string;
  type: string;
  value: unknown;
}

export interface Report {
  kind: InspectKind;
  ids: string[];
  source: "cache" | "rest";
  route?: string;
  raw: unknown;
  primary?: SnowflakeField;
  snowflakes: SnowflakeField[];
  flags: FlagField[];
  permissions: PermissionField[];
  computed?: Breakdown;
  computedError?: string;
  facts: Fact[];
  hidden: HiddenField[];
}

export interface RecentEntry {
  seq: number;
  kind: "dispatch" | "request" | "";
  type: string;
  at: string;
  gatewaySeq?: number;
  size: number;
  truncated?: boolean;
  error?: string;
  payload?: unknown;
}

export interface RecentResult {
  capturing: boolean;
  capacity: number;
  entries: RecentEntry[];
}

export interface DebugSettings {
  inline_ids: boolean;
  capture_events: boolean;
  raw_json_default: boolean;
}
