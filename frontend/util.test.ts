import { describe, expect, it } from "vitest";
import { decodeSnowflake, formatAge, inspectorSubtitle, readSettings } from "./util";

it("labels the inspected resource rather than its optional server or parent channel", () => {
  const id = "1300000000000000001";
  const parent = "987654321012345678";
  expect(inspectorSubtitle({ kind: "emoji", ids: [id, parent] })).toBe(`emoji ${id}`);
  expect(inspectorSubtitle({ kind: "emoji", ids: [id] })).toBe(`emoji ${id}`);
  expect(inspectorSubtitle({ kind: "message", ids: [parent, id] })).toBe(`message ${id}`);
  expect(inspectorSubtitle({ kind: "member", ids: [parent, id] })).toBe(`member ${id}`);
  expect(inspectorSubtitle({ kind: "role", ids: [parent, id] })).toBe(`role ${id}`);
  expect(inspectorSubtitle({ kind: "sticker", ids: [id] })).toBe(`sticker ${id}`);
  expect(inspectorSubtitle({ kind: "sticker", ids: [id, parent] })).toBe(`sticker ${id}`);
  expect(inspectorSubtitle({ kind: "sound", ids: [parent, id] })).toBe(`sound ${id}`);
});

describe("decodeSnowflake", () => {
  it("decodes every field of a snowflake", () => {
    expect(decodeSnowflake("175928847299117063")).toEqual({
      id: "175928847299117063",
      unixMs: 1462015105796,
      workerId: 1,
      processId: 0,
      increment: 7,
    });
  });

  it("keeps precision for IDs above 2^53", () => {
    expect(decodeSnowflake("1300000000000000001")?.increment).toBe(1);
  });

  it("rejects strings that are not snowflakes", () => {
    expect(decodeSnowflake("abc")).toBeUndefined();
    expect(decodeSnowflake("99999999999999999999")).toBeUndefined();
  });
});

describe("formatAge", () => {
  it("uses the two largest units", () => {
    expect(formatAge(400 * 86_400_000 + 3_600_000)).toBe("1y 35d");
    expect(formatAge(90_000)).toBe("1m 30s");
    expect(formatAge(0)).toBe("0s");
  });
});

describe("readSettings", () => {
  it("falls back to defaults for missing or mistyped values", () => {
    expect(readSettings({ capture_events: true, inline_ids: "yes" })).toEqual({
      inline_ids: true,
      capture_events: true,
      raw_json_default: false,
    });
  });
});
