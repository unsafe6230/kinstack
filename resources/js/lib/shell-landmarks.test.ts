import { describe, expect, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * Landmark regression tests for the application shell.
 *
 * The authenticated shell used to hang `id="main-content"` on `UDashboardGroup`,
 * which renders a `<div>`: the skip link jumped at a box, not at a landmark.
 * These tests pin the shape of the fix to the source, because this repository
 * has no DOM test environment.
 */
const JS_ROOT = join(import.meta.dir, "..");
const LAYOUTS = join(JS_ROOT, "layouts");
const PAGES = join(JS_ROOT, "pages");

function source(file: string): string {
  return readFileSync(file, "utf8");
}

function layout(file: string): string {
  return source(join(LAYOUTS, file));
}

/** The SFC template block only — script comments must not satisfy these checks. */
function template(file: string): string {
  const text = source(file);
  const start = text.indexOf("\n<template>");
  return start === -1 ? text : text.slice(start);
}

function moduleTemplate(file: string): string {
  return template(join(LAYOUTS, file));
}

function occurrences(haystack: string, needle: string): number {
  return haystack.split(needle).length - 1;
}

const MAIN_ID = 'id="main-content"';

describe("shell landmarks", () => {
  test("AppLayout puts the landmark on a real <main>, not on the dashboard group", () => {
    const body = moduleTemplate("AppLayout.vue");

    expect(body).toContain("<main");
    expect(body).toContain(MAIN_ID);
    expect(body).toContain('tabindex="-1"');

    // Exactly one <main> in the layout, and it carries both attributes.
    expect(occurrences(body, "<main")).toBe(1);
    const main = body.match(/<main\b[^>]*>/s)?.[0] ?? "";
    expect(main).toContain(MAIN_ID);
    expect(main).toContain('tabindex="-1"');

    // The group keeps its own layout markup but is no longer the target.
    expect(body).toMatch(/<UDashboardGroup\b/);
    expect(body).not.toMatch(/<UDashboardGroup\b[^>]*id="main-content"/s);
    expect(body).not.toMatch(/<UDashboardGroup\b[^>]*tabindex/s);
  });

  test("the page content sits inside the landmark", () => {
    const body = moduleTemplate("AppLayout.vue");
    const mainStart = body.indexOf("<main");
    const mainEnd = body.indexOf("</main>");

    expect(mainStart).toBeGreaterThan(-1);
    expect(mainEnd).toBeGreaterThan(mainStart);
    expect(body.slice(mainStart, mainEnd)).toContain("<slot />");
  });

  test("no layout declares the landmark more than once", () => {
    // Globbed rather than hardcoded: a new layout that copied the landmark
    // wholesale would break the rendered document, not just this list.
    const layouts = readdirSync(LAYOUTS).filter((file) => file.endsWith(".vue"));

    expect(layouts).toContain("AppLayout.vue");
    for (const file of layouts) {
      expect(occurrences(layout(file), MAIN_ID), file).toBeLessThanOrEqual(1);
    }
    // AppLayout owns exactly one: the landmark it wraps the page content in.
    expect(occurrences(layout("AppLayout.vue"), MAIN_ID)).toBe(1);
  });

  // Layouts are nested, so uniqueness is a property of the rendered document,
  // not of the directory: each page is exactly one layout chain, and every
  // chain must expose exactly one landmark for the skip link in BaseLayout.
  test("every layout chain exposes exactly one main-content target", () => {
    const chains = [
      ["BaseLayout.vue", "AppLayout.vue"],
      ["BaseLayout.vue", "AppLayout.vue", "SettingsLayout.vue"],
      ["BaseLayout.vue", "AuthLayout.vue"],
      ["BaseLayout.vue", "PublicLayout.vue"],
    ];

    for (const chain of chains) {
      const total = chain.reduce((sum, file) => sum + occurrences(layout(file), MAIN_ID), 0);
      expect(total, chain.join(" > ")).toBe(1);
    }
  });

  test("BaseLayout-only pages own the single main-content target", () => {
    for (const name of [
      "errors/not-found.vue",
      "errors/server.vue",
      "system/NotFoundView.vue",
      "system/SystemStateView.vue",
    ]) {
      const body = source(join(PAGES, name));
      expect(occurrences(body, MAIN_ID), name).toBe(1);
      expect(body, name).toMatch(/<main\b[^>]*id="main-content"[^>]*tabindex="-1"/s);
    }
  });

  test("BaseLayout owns the skip link that points at the landmark", () => {
    const base = moduleTemplate("BaseLayout.vue");
    const skip = base.match(/<a\b[\s\S]*?<\/a>/)?.[0] ?? "";

    expect(skip).toContain('href="#main-content"');
    expect(skip).toContain("sr-only");
    expect(skip).toContain("focus:not-sr-only");
    expect(skip).toContain("focus:top-20");
    expect(occurrences(base, 'href="#main-content"')).toBe(1);
  });

  test("BaseLayout carries the polite route announcer next to the skip link", () => {
    const base = moduleTemplate("BaseLayout.vue");
    const announcer = base.match(/<div\b[^>]*id="route-announcer"[^>]*>/s)?.[0] ?? "";

    expect(announcer).toContain('role="status"');
    expect(announcer).toContain('aria-live="polite"');
    expect(announcer).toContain("sr-only");
  });

  test("app.ts focuses the landmark and announces only on non-initial navigations", () => {
    const entry = source(join(JS_ROOT, "app.ts"));
    expect(entry).toContain("shouldManageRouteFocus(event.detail.type, document.activeElement)");
    expect(entry).toContain("focusMainContent(document)");
    expect(entry).toContain("announce(document, pageAnnouncement(document.title))");
  });

  test("the sidebar navigation is a named <nav> landmark", () => {
    const body = moduleTemplate("AppLayout.vue");
    const nav = body.match(/<nav\b[^>]*>/s)?.[0] ?? "";

    expect(nav).toContain("aria-label");
    expect(nav).toContain("shell.nav.label");

    // The navigation menus live inside that landmark, not beside it.
    const navStart = body.indexOf(nav);
    const navEnd = body.indexOf("</nav>", navStart);
    expect(navEnd).toBeGreaterThan(navStart);
    const inside = body.slice(navStart, navEnd);
    expect(occurrences(inside, "<UNavigationMenu")).toBe(occurrences(body, "<UNavigationMenu"));
    expect(occurrences(inside, "<UNavigationMenu")).toBe(2);
  });
});
