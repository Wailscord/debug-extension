import type { TestModeApplication } from "@wailscord/api";
import { expect, test } from "vitest";
import { testModeFacts } from "./testModeFacts";

const app: TestModeApplication = { id: "1393381343232001001", name: "Orbit", embedded: false, socialLayer: false };

test.each([
  ["https://1393381343232001001.discordsays.com", "Discord Proxy"],
  ["https://11.discordsays.com", "Custom origin"],
  ["http://[::1]:3030/private-path?custom=value", "Localhost"],
  ["https://other.example/private-path?custom=value", "Custom origin"],
])("%s is classified without showing the address", (originUrl, label) => {
  const facts = testModeFacts({ ...app, embedded: true, originUrl });
  expect(facts).toContainEqual(expect.objectContaining({ key: "origin", value: label }));
  expect(JSON.stringify(facts)).not.toMatch(/https?:|private-|other\.example|3030|custom=value|branches/);
});

test.each([[0, "0"], [2, "2"], ["loading", "Loading"], ["unavailable", "Unavailable"]] as const)("branches %s show as %s", (branches, value) => {
  expect(testModeFacts({ ...app, branches })).toContainEqual(expect.objectContaining({ key: "branches", value }));
});
