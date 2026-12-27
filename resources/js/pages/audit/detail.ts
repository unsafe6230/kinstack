// Pure presentation helpers for the audit entry detail drawer.

import type { AuditEntry } from "@/lib/contracts/audit";

export const NOT_RECORDED = "Not recorded";

export interface AuditMetadataRow {
  key: string;
  value: string;
}

export function formatAuditReason(reason: string | null | undefined): string {
  const trimmed = reason?.trim();
  return trimmed ? trimmed : NOT_RECORDED;
}

export function formatAuditState(state: AuditEntry["before_state"] | null | undefined): string {
  if (!state || Object.keys(state).length === 0) {
    return NOT_RECORDED;
  }
  return JSON.stringify(state, null, 2);
}

export function formatAuditMetadata(metadata: AuditEntry["metadata"] | null | undefined): AuditMetadataRow[] {
  if (!metadata) {
    return [];
  }
  return Object.entries(metadata)
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([key, value]) => ({ key, value: value ?? "" }));
}
