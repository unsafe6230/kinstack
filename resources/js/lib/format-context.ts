/**
 * Shared formatting context. App initialization syncs it from the `timezone`
 * Inertia shared prop; formatters fall back to UTC when the prop is absent or
 * carries an unknown IANA zone.
 */
export const DEFAULT_TIME_ZONE = "UTC";

export interface FormatContext {
  timezone: string;
}

let current: FormatContext = { timezone: DEFAULT_TIME_ZONE };

/** Keeps an unknown zone from throwing inside Intl.DateTimeFormat. */
export function resolveTimeZone(timeZone: string | null | undefined): string {
  const candidate = timeZone?.trim() ?? "";
  if (!candidate) {
    return DEFAULT_TIME_ZONE;
  }
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: candidate }).format(0);
    return candidate;
  } catch {
    return DEFAULT_TIME_ZONE;
  }
}

export function getFormatContext(): FormatContext {
  return { ...current };
}

/** Updates the active timezone; blank or invalid values fall back to UTC. */
export function setFormatContext(next: Partial<FormatContext>): FormatContext {
  if (next.timezone !== undefined) {
    current = { timezone: resolveTimeZone(next.timezone) };
  }
  return getFormatContext();
}

export function resetFormatContext(): FormatContext {
  current = { timezone: DEFAULT_TIME_ZONE };
  return getFormatContext();
}

export interface SharedFormatContextProps {
  timezone?: string | null;
}

/** Adopts the shared Inertia timezone prop, defaulting to UTC when absent. */
export function syncFormatContextFromProps(props: SharedFormatContextProps): FormatContext {
  return setFormatContext({ timezone: props.timezone ?? "" });
}
