import type { TestModeApplication } from "@wailscord/api";
import type { Fact } from "./types";

function originType(id: string, value: string) {
  const url = new URL(value);
  if (url.origin === `https://${id}.discordsays.com`) return "Discord Proxy";
  if (url.hostname === "localhost" || url.hostname === "127.0.0.1" || url.hostname === "[::1]") return "Localhost";
  return "Custom origin";
}

function branchCount(branches: NonNullable<TestModeApplication["branches"]>) {
  if (branches === "loading") return "Loading";
  return branches === "unavailable" ? "Unavailable" : String(branches);
}

export function testModeFacts({ id, embedded, originUrl, socialLayer, branches }: TestModeApplication): Fact[] {
  const facts: Fact[] = [
    { key: "embedded", label: "Embedded Activity", value: embedded ? "Yes" : "No", kind: "text" },
    { key: "social", label: "Social SDK", value: socialLayer ? "Yes" : "No", kind: "text" },
  ];
  if (originUrl) facts.push({ key: "origin", label: "URL origin type", value: originType(id, originUrl), kind: "text" });
  if (branches !== undefined) facts.push({ key: "branches", label: "Library branches", value: branchCount(branches), kind: "text" });
  return facts;
}
