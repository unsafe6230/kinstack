import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";

import {
  type FieldError,
  type FocusDoc,
  attachLabels,
  fallbackLabel,
  focusFirstInvalid,
  normaliseErrors,
  withoutGeneralErrors,
} from "./form-errors";

describe("normaliseErrors", () => {
  test("flattens a string and a string array in insertion order", () => {
    expect(normaliseErrors({ name: "Required", code: ["Too short", "Already used"] })).toEqual([
      { field: "name", message: "Required", label: "Name" },
      { field: "code", message: "Too short", label: "Code" },
      { field: "code", message: "Already used", label: "Code" },
    ]);
  });

  test("treats a missing bag as no errors", () => {
    expect(normaliseErrors(undefined)).toEqual([]);
    expect(normaliseErrors(null)).toEqual([]);
  });

  test("skips empty messages but keeps the rest", () => {
    expect(normaliseErrors({ name: ["", "Required"], rank: "" })).toEqual([
      { field: "name", message: "Required", label: "Name" },
    ]);
  });

  test("derives a readable fallback label", () => {
    expect(normaliseErrors({ project_public_id: "Choose one" })[0]?.label).toBe("Project public id");
    expect(normaliseErrors({ paid_date: "Required" })[0]?.label).toBe("Paid date");
  });

  test("leaves an empty field name alone", () => {
    expect(fallbackLabel("")).toBe("");
  });
});

describe("withoutGeneralErrors", () => {
  test("drops request-level keys and keeps field errors", () => {
    expect(
      withoutGeneralErrors({
        form: "Something failed",
        message: "Nope",
        error: "Boom",
        auth: "Bad credentials",
        email: "Required",
        code: ["Too short"],
      }),
    ).toEqual({ email: "Required", code: ["Too short"] });
  });

  test("treats a missing bag as empty", () => {
    expect(withoutGeneralErrors(undefined)).toEqual({});
    expect(withoutGeneralErrors(null)).toEqual({});
  });
});

describe("attachLabels", () => {
  test("uses the supplied label and keeps the fallback for the rest", () => {
    const errors: FieldError[] = normaliseErrors({ reason: "Required", amount: "Too low" });
    expect(attachLabels(errors, { reason: "Rejection reason" })).toEqual([
      { field: "reason", message: "Required", label: "Rejection reason" },
      { field: "amount", message: "Too low", label: "Amount" },
    ]);
  });
});

function fakeDoc(elements: Record<string, { focus: () => void; scroll: (opts?: object) => void }>): FocusDoc {
  return {
    querySelector(sel: string) {
      const found = elements[sel];
      if (!found) {
        return null;
      }
      return { focus: found.focus, scrollIntoView: found.scroll };
    },
  };
}

describe("focusFirstInvalid", () => {
  test("prefers data-field over the id lookup", () => {
    const calls: string[] = [];
    const doc = fakeDoc({
      '[data-field="reason"]': { focus: () => calls.push("data-field"), scroll: () => {} },
      "#field-reason": { focus: () => calls.push("id"), scroll: () => {} },
    });
    expect(focusFirstInvalid(doc, [{ field: "reason", message: "Required" }])).toBe(true);
    expect(calls).toEqual(["data-field"]);
  });

  test("falls back to the id and scrolls the field into the centre", () => {
    const calls: string[] = [];
    const doc = fakeDoc({
      "#field-name": {
        focus: () => calls.push("focus"),
        scroll: (opts) => calls.push(`scroll:${JSON.stringify(opts)}`),
      },
    });
    expect(focusFirstInvalid(doc, [{ field: "name", message: "Required" }])).toBe(true);
    expect(calls).toEqual(["focus", 'scroll:{"block":"center","behavior":"smooth"}']);
  });

  test("uses auto scrolling when the reader asked for reduced motion", () => {
    const calls: string[] = [];
    const doc = fakeDoc({
      '[data-field="name"]': {
        focus: () => calls.push("focus"),
        scroll: (opts) => calls.push(`scroll:${JSON.stringify(opts)}`),
      },
    });
    expect(focusFirstInvalid(doc, [{ field: "name", message: "Required" }], "field-", true)).toBe(true);
    expect(calls).toEqual(["focus", 'scroll:{"block":"center","behavior":"auto"}']);
  });

  test("resolves a wrapper to its first focusable control", () => {
    const calls: string[] = [];
    const nested = {
      focus: () => calls.push("nested-focus"),
      scrollIntoView: (opts?: object) => calls.push(`nested-scroll:${JSON.stringify(opts)}`),
    };
    const doc: FocusDoc = {
      querySelector(sel: string) {
        if (sel !== '[data-field="scopes"]') {
          return null;
        }
        return {
          focus: () => calls.push("wrapper-focus"),
          scrollIntoView: () => calls.push("wrapper-scroll"),
          matches: () => false,
          querySelector: () => nested,
        } as ReturnType<FocusDoc["querySelector"]>;
      },
    };
    expect(focusFirstInvalid(doc, [{ field: "scopes", message: "Choose one" }])).toBe(true);
    expect(calls).toEqual(["nested-focus", 'nested-scroll:{"block":"center","behavior":"smooth"}']);
  });

  test("escapes quotes in field names", () => {
    const seen: string[] = [];
    const doc: FocusDoc = {
      querySelector(sel: string) {
        seen.push(sel);
        return null;
      },
    };
    expect(focusFirstInvalid(doc, [{ field: 'a"b', message: "Required" }])).toBe(false);
    expect(seen).toContain('[data-field="a\\"b"]');
  });

  test("returns false when nothing matches", () => {
    expect(focusFirstInvalid(fakeDoc({}), [{ field: "gone", message: "Required" }])).toBe(false);
  });
});

/**
 * No DOM here, so the wiring is pinned in the source: the summary is the one
 * region a screen reader announces after a failed submit, and it moves focus
 * itself so every form that renders it gets the same behaviour.
 */
describe("the error summary is wired for assistive tech and focus", () => {
  const components = join(import.meta.dir, "..", "components");

  test("AppFormErrorSummary exposes role=alert", () => {
    const source = readFileSync(join(components, "AppFormErrorSummary.vue"), "utf8");
    expect(source).toContain('role="alert"');
  });

  test("AppFormErrorSummary focuses the first invalid field", () => {
    const source = readFileSync(join(components, "AppFormErrorSummary.vue"), "utf8");
    expect(source).toContain("focusFirstInvalid");
    expect(source).toContain("prefersReducedMotion");
  });
});
