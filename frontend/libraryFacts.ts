import type { LibraryContext, LibraryDetails } from "@wailscord/api";
import type { Fact } from "./types";
import { decodeSnowflake } from "./util";

type LibraryGame = Pick<LibraryContext, "applicationId" | "branchId" | "skuId">;

const text = (key: string, label: string, value: string): Fact => ({ key, label, kind: "text", value });
const date = (key: string, label: string, ms: number): Fact => ({ key, label, kind: "time", ms, value: new Date(ms).toISOString() });

function identified(key: string, label: string, id: string): Fact[] {
  const created = decodeSnowflake(id);
  return [
    { key, label: `${label} ID`, kind: "markup", value: id },
    ...(created ? [date(`${key}-created`, `${label} created`, created.unixMs)] : []),
  ];
}

export function libraryFacts({ applicationId, branchId, skuId }: LibraryGame, details: LibraryDetails): Fact[] {
  return [
    ...(details.addedAt === undefined ? [] : [date("added", "Added to Library", details.addedAt)]),
    ...(applicationId === branchId ? [text("branch", "Branch", "Master (application ID)")] : identified("branch", "Branch", branchId)),
    ...identified("sku", "SKU", skuId),
    text("flags", "Library flags", String(details.flags)),
    text("private", "Play status", details.private ? "Private" : "Uses activity settings"),
    text("overlay", "Overlay", details.overlayDisabled ? "Disabled for this game" : "Uses overlay settings"),
  ];
}
