import { beforeEach, describe, expect, test } from "bun:test";

import { resetFormatContext, setFormatContext } from "./format-context";
import { formatDateTime, formatRelativeTime } from "./formatters";

describe("formatters", () => {
  beforeEach(() => {
    resetFormatContext();
  });

  test("returns a dash for empty or invalid dates", () => {
    expect(formatDateTime("not-a-date")).toBe("-");
    expect(formatDateTime(null)).toBe("-");
    expect(formatDateTime(undefined)).toBe("-");
  });

  test("formats dates in English locale", () => {
    expect(formatDateTime("2026-10-20T03:00:00")).toContain("Oct 20, 2026");
  });

  test("formats timestamps in UTC by default", () => {
    const output = formatDateTime("2026-10-20T20:00:00Z");
    expect(output).toContain("Oct 20, 2026");
    expect(output).toContain("8:00");
  });

  test("formats timestamps in the configured Asia/Jakarta timezone", () => {
    setFormatContext({ timezone: "Asia/Jakarta" });
    const output = formatDateTime("2026-10-20T20:00:00Z");
    expect(output).toContain("Oct 21, 2026");
    expect(output).toContain("3:00");
  });

  test("accepts an explicit timezone override", () => {
    setFormatContext({ timezone: "UTC" });
    const output = formatDateTime("2026-10-20T20:00:00Z", "Asia/Jakarta");
    expect(output).toContain("Oct 21, 2026");
  });

  test("falls back to UTC when the configured timezone is invalid", () => {
    setFormatContext({ timezone: "Not/A_Zone" });
    const output = formatDateTime("2026-10-20T20:00:00Z");
    expect(output).toContain("Oct 20, 2026");
    expect(output).toContain("8:00");
  });

  test("formats relative time in English", () => {
    const past = new Date(Date.now() - 2 * 60 * 60 * 1000).toISOString();
    expect(formatRelativeTime(past)).toContain("hours ago");
  });

  test("relative time ignores configured timezone and invalid zones safely", () => {
    const past = new Date(Date.now() - 2 * 60 * 60 * 1000).toISOString();
    setFormatContext({ timezone: "Asia/Jakarta" });
    expect(formatRelativeTime(past)).toContain("hours ago");
    expect(formatRelativeTime(past, "Not/A_Zone")).toContain("hours ago");
  });
});
