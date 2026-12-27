import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";

import { type MatchMediaLike, REDUCED_MOTION_QUERY, prefersReducedMotion, viewTransitionEnabled } from "./motion";

function env(matches: boolean): MatchMediaLike {
  return { matchMedia: () => ({ matches }) };
}

describe("prefersReducedMotion", () => {
  test("is true when the query matches", () => {
    expect(prefersReducedMotion(env(true))).toBe(true);
  });

  test("is false when the query does not match", () => {
    expect(prefersReducedMotion(env(false))).toBe(false);
  });

  test("is false without an environment", () => {
    expect(prefersReducedMotion(null)).toBe(false);
    expect(prefersReducedMotion(undefined)).toBe(false);
  });

  test("is false when matchMedia throws", () => {
    const broken: MatchMediaLike = {
      matchMedia: () => {
        throw new Error("unsupported");
      },
    };
    expect(prefersReducedMotion(broken)).toBe(false);
  });

  test("asks for the reduced-motion query", () => {
    const seen: string[] = [];
    prefersReducedMotion({
      matchMedia: (query) => {
        seen.push(query);
        return { matches: false };
      },
    });
    expect(seen).toEqual([REDUCED_MOTION_QUERY]);
    expect(REDUCED_MOTION_QUERY).toBe("(prefers-reduced-motion: reduce)");
  });
});

describe("viewTransitionEnabled", () => {
  test("mirrors the preference", () => {
    expect(viewTransitionEnabled(env(true))).toBe(false);
    expect(viewTransitionEnabled(env(false))).toBe(true);
    expect(viewTransitionEnabled(null)).toBe(true);
    expect(viewTransitionEnabled(undefined)).toBe(true);
  });
});

/**
 * No DOM here, so the wiring is pinned in the source: the stylesheet must carry
 * the motion override and the entry point must ask this module before animating
 * page transitions. Either half alone leaves a gap.
 */
describe("reduced motion is wired into the app", () => {
  const root = join(import.meta.dir, "..", "..", "..");

  test("global.css disables animation and transitions under the media query", () => {
    const css = readFileSync(join(root, "resources", "css", "global.css"), "utf8");
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{/);
    expect(css).toContain("animation-duration: 0.01ms !important;");
    expect(css).toContain("transition-duration: 0.01ms !important;");
  });

  test("app.ts asks viewTransitionEnabled before enabling view transitions", () => {
    const source = readFileSync(join(root, "resources", "js", "app.ts"), "utf8");
    expect(source).toMatch(/viewTransition:\s*viewTransitionEnabled\(/);
    expect(source).not.toContain("viewTransition: true");
  });
});
