import { describe, expect, test } from "bun:test";

import { formatAuditMetadata, formatAuditReason, formatAuditState, NOT_RECORDED } from "./detail";

describe("formatAuditReason", () => {
  test("returns trimmed text when recorded", () => {
    expect(formatAuditReason("  Approved by admin  ")).toBe("Approved by admin");
  });

  test("returns an explicit empty state when missing or blank", () => {
    expect(formatAuditReason(undefined)).toBe(NOT_RECORDED);
    expect(formatAuditReason("")).toBe(NOT_RECORDED);
    expect(formatAuditReason("   ")).toBe(NOT_RECORDED);
  });
});

describe("formatAuditState", () => {
  test("formats recorded state as readable JSON", () => {
    const formatted = formatAuditState({ active: false, roles: ["admin", "auditor"], count: 0 });

    expect(formatted).toBe(JSON.stringify({ active: false, roles: ["admin", "auditor"], count: 0 }, null, 2));
    expect(formatted).toContain('\n  "active": false');
  });

  test("keeps falsey values instead of treating them as missing", () => {
    expect(formatAuditState({ active: false })).not.toBe(NOT_RECORDED);
    expect(formatAuditState({ count: 0 })).not.toBe(NOT_RECORDED);
  });

  test("returns an explicit empty state when missing or empty", () => {
    expect(formatAuditState(undefined)).toBe(NOT_RECORDED);
    expect(formatAuditState(null)).toBe(NOT_RECORDED);
    expect(formatAuditState({})).toBe(NOT_RECORDED);
  });
});

describe("formatAuditMetadata", () => {
  test("returns key/value rows sorted by key without mutating input", () => {
    const metadata = { zone: "primary", actor_role: "admin", request_source: "web" };

    expect(formatAuditMetadata(metadata)).toEqual([
      { key: "actor_role", value: "admin" },
      { key: "request_source", value: "web" },
      { key: "zone", value: "primary" },
    ]);
    expect(Object.keys(metadata)).toEqual(["zone", "actor_role", "request_source"]);
  });

  test("keeps recorded empty values and returns no rows when missing", () => {
    expect(formatAuditMetadata({ note: "" })).toEqual([{ key: "note", value: "" }]);
    expect(formatAuditMetadata(undefined)).toEqual([]);
    expect(formatAuditMetadata({})).toEqual([]);
  });
});
