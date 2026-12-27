import { describe, expect, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * Filters re-request rows with `preserveState`, so the table keeps rendering the
 * previous page while the next one is in flight. Unless the table says it is
 * loading, the screen is indistinguishable from a finished filter that returned
 * the same rows. This is the gate that stops tables from silently losing that
 * signal again: a table without `:loading="pending"` fails before it ships.
 *
 * The bindings come from `usePageVisit`, so the same file must also consume the
 * composable — a `:loading` bound to an undefined identifier is not a fix.
 */
const root = new URL("../../..", import.meta.url).pathname;
const sourceRoot = join(root, "resources/js");

function vueFiles(dir: string): string[] {
  const found: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      found.push(...vueFiles(path));
    } else if (entry.name.endsWith(".vue")) {
      found.push(path);
    }
  }
  return found;
}

const TABLE_TAG = /<UTable\b/g;
const LOADING_FIRST_ATTRIBUTE = /<UTable\s+:loading="pending"/g;

function count(pattern: RegExp, source: string): number {
  // `match` allocates; a fresh regex per call keeps `lastIndex` out of the way.
  return source.match(new RegExp(pattern.source, "g"))?.length ?? 0;
}

describe("table loading state", () => {
  const files = vueFiles(sourceRoot).filter((file) => readFileSync(file, "utf8").includes("<UTable"));

  test("there are tables to check", () => {
    expect(files.length).toBeGreaterThan(0);
  });

  test("every table file binds :loading=\u0022pending\u0022 and uses usePageVisit", () => {
    const offenders: string[] = [];
    for (const file of files) {
      const source = readFileSync(file, "utf8");
      const name = file.replace(`${root}/`, "");
      if (!source.includes(':loading="pending"')) {
        offenders.push(`${name} renders <UTable> without :loading="pending"`);
      }
      if (!source.includes("usePageVisit(")) {
        offenders.push(`${name} binds :loading without usePageVisit()`);
      }
    }
    expect(offenders).toEqual([]);
  });

  test("every <UTable> tag itself carries the loading binding", () => {
    const offenders: string[] = [];
    for (const file of files) {
      const source = readFileSync(file, "utf8");
      const tags = count(TABLE_TAG, source);
      const bound = count(LOADING_FIRST_ATTRIBUTE, source);
      if (tags !== bound) {
        offenders.push(`${file.replace(`${root}/`, "")}: ${tags} <UTable> tag(s), ${bound} with :loading="pending"`);
      }
    }
    expect(offenders).toEqual([]);
  });

  test("the check would notice a table without a loading state", () => {
    // Guard the guard: the assertions above must fail on an untouched table.
    const source = `<UTable :data="rows" :columns="columns" />`;
    expect(count(TABLE_TAG, source)).toBe(1);
    expect(count(LOADING_FIRST_ATTRIBUTE, source)).toBe(0);
    expect(source.includes(':loading="pending"')).toBe(false);
    expect(source.includes("usePageVisit(")).toBe(false);
  });
});
