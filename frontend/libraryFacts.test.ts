import type { LibraryDetails } from "@wailscord/api";
import { expect, test } from "vitest";
import { libraryFacts } from "./libraryFacts";

const applicationId = "1393381343232001001", branchId = "175928847299117063", skuId = "4194304";
const details: LibraryDetails = {
  name: "Orbit", addedAt: Date.UTC(2026, 2, 1, 10, 12, 34), flags: 0x80000006, private: true, overlayDisabled: true, changesAt: Infinity,
};

test("the branch and product have their own creation dates, distinct from when the game was added", () => {
  const facts = libraryFacts({ applicationId, branchId, skuId }, details);
  expect(Object.fromEntries(facts.map(({ key, value }) => [key, value]))).toEqual({
    added: "2026-03-01T10:12:34.000Z",
    branch: branchId,
    "branch-created": "2016-04-30T11:18:25.796Z",
    sku: skuId,
    "sku-created": "2015-01-01T00:00:00.001Z",
    flags: "2147483654",
    private: "Private",
    overlay: "Disabled for this game",
  });
});

test("the master branch uses the application ID and a missing date stays missing", () => {
  const facts = libraryFacts({ applicationId, branchId: applicationId, skuId }, { ...details, addedAt: undefined });
  expect(facts).toContainEqual(expect.objectContaining({ key: "branch", value: "Master (application ID)" }));
  expect(facts.some(({ key }) => key === "branch-created" || key === "added")).toBe(false);
});
