import { beforeEach, describe, expect, test } from "bun:test";

import {
  DEFAULT_TIME_ZONE,
  getFormatContext,
  resetFormatContext,
  resolveTimeZone,
  setFormatContext,
  syncFormatContextFromProps,
} from "./format-context";

describe("format context", () => {
  beforeEach(() => {
    resetFormatContext();
  });

  test("defaults to UTC", () => {
    expect(getFormatContext().timezone).toBe(DEFAULT_TIME_ZONE);
    expect(DEFAULT_TIME_ZONE).toBe("UTC");
  });

  test("syncs the shared timezone prop", () => {
    expect(syncFormatContextFromProps({ timezone: "Asia/Jakarta" }).timezone).toBe("Asia/Jakarta");
    expect(getFormatContext().timezone).toBe("Asia/Jakarta");
  });

  test("falls back to UTC for missing or invalid timezone props", () => {
    expect(syncFormatContextFromProps({ timezone: "Asia/Jakarta" }).timezone).toBe("Asia/Jakarta");
    expect(syncFormatContextFromProps({}).timezone).toBe("UTC");
    expect(syncFormatContextFromProps({ timezone: "Not/A_Zone" }).timezone).toBe("UTC");
    expect(setFormatContext({ timezone: "  " }).timezone).toBe("UTC");
    expect(resolveTimeZone("Mars/Olympus_Mons")).toBe("UTC");
  });
});
