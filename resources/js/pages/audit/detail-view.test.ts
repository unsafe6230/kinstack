import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * Source-level guard for the audit detail surface. The repository has no DOM
 * test environment, so these assertions pin the accessible entry points and
 * the metadata fields the drawer must render.
 */
const dir = import.meta.dir;

function source(file: string): string {
  return readFileSync(join(dir, file), "utf8");
}

describe("audit detail view", () => {
  const index = source("IndexView.vue");
  const columns = source("columns.ts");
  const cell = source("components/AuditEntryActionCell.vue");
  const drawer = source("components/AuditEntryDetail.vue");

  test("desktop rows expose an explicit labelled details action", () => {
    expect(columns).toContain("AuditEntryActionCell");
    expect(columns).toContain("createAuditColumns(ctx: AuditColumnsContext)");
    expect(cell).toContain('label="View details"');
    expect(cell).toContain("aria-label");
    expect(cell).toContain("emit('view', entry)");
  });

  test("mobile cards expose the same explicit details action", () => {
    expect(index).toContain('label="View details"');
    expect(index).toContain('@click="openDetail(entry)"');
    expect(index).toContain('<AuditEntryDetail v-model:open="detailOpen" :entry="selectedEntry" />');
  });

  test("drawer renders request context, reason, states and metadata", () => {
    expect(drawer).toContain("<USlideover");
    for (const field of [
      "entry.actor_key",
      "entry.request_id",
      "entry.occurred_at",
      "actionLabel(entry.action)",
      "entry.resource",
      "entry.method",
      "statusColor(entry.status)",
      "outcomeLabel(entry.outcome)",
      "formatAuditReason",
      "formatAuditState",
      "formatAuditMetadata",
      "Before state",
      "After state",
      "Metadata",
      "NOT_RECORDED",
    ]) {
      expect(drawer, field).toContain(field);
    }
  });

  test("drawer wires before_state, after_state, metadata and reason fields", () => {
    expect(drawer).toContain("props.entry?.before_state");
    expect(drawer).toContain("props.entry?.after_state");
    expect(drawer).toContain("props.entry?.metadata");
    expect(drawer).toContain("props.entry?.reason");
  });

  test("new audit components keep icon names in the registry", () => {
    for (const file of [cell, drawer]) {
      expect(file).not.toMatch(/i-(bi|material-symbols|lucide|heroicons|mdi|ph|tabler|simple-icons)[:-]/);
    }
  });
});
