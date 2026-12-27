/** One validation message, tied to the field that produced it. */
export interface FieldError {
  field: string;
  message: string;
  label?: string;
}

/** Request-level keys that name the failure rather than a control. */
export const GENERAL_ERROR_KEYS = ["form", "message", "error", "auth"] as const;

/** A field name is still readable when nobody supplied a label: `paid_date`
 *  becomes `Paid date` rather than an empty heading in the error summary. */
export function fallbackLabel(field: string): string {
  const words = field.replaceAll("_", " ");
  return words.length === 0 ? field : words.charAt(0).toUpperCase() + words.slice(1);
}

/** Drop keys that have no matching control so the summary only lists fields. */
export function withoutGeneralErrors(
  errors: Record<string, string | string[] | undefined> | undefined | null,
): Record<string, string | string[]> {
  const bag: Record<string, string | string[]> = {};
  for (const [field, value] of Object.entries(errors ?? {})) {
    if (value === undefined || value === null || (GENERAL_ERROR_KEYS as readonly string[]).includes(field)) {
      continue;
    }
    bag[field] = value as string | string[];
  }
  return bag;
}

/**
 * Flatten an Inertia/Laravel error bag into one ordered list. A field can carry
 * a single string or an array, and empty entries are noise, not errors.
 */
export function normaliseErrors(errors: Record<string, string | string[]> | undefined | null): FieldError[] {
  const normalised: FieldError[] = [];
  for (const [field, value] of Object.entries(errors ?? {})) {
    if (value === null || value === undefined) {
      continue;
    }
    const messages = Array.isArray(value) ? value : [value];
    for (const message of messages) {
      if (typeof message !== "string" || message.trim().length === 0) {
        continue;
      }
      normalised.push({ field, message, label: fallbackLabel(field) });
    }
  }
  return normalised;
}

/** Replace fallback labels with the labels the screen already knows. */
export function attachLabels(errors: FieldError[], labels: Record<string, string>): FieldError[] {
  return errors.map((error) => {
    const label = labels[error.field];
    return label ? { ...error, label } : { ...error };
  });
}

/**
 * The smallest document surface the focus helper needs. Keeping it structural
 * lets a test pass a fake document instead of a browser.
 */
export interface FocusDoc {
  querySelector(
    sel: string,
  ): { focus(): void; scrollIntoView(opts?: { block?: string; behavior?: string }): void } | null;
}

type Focusable = NonNullable<ReturnType<FocusDoc["querySelector"]>> & {
  matches?: (selector: string) => boolean;
  querySelector?: FocusDoc["querySelector"];
};

const FOCUSABLE = "input, select, textarea, button, a[href], [tabindex]:not([tabindex='-1'])";

function cssAttributeValue(value: string): string {
  return value.replaceAll("\\", "\\\\").replaceAll('"', '\\"');
}

/** A wrapper can carry `data-field` while the real control sits inside it. */
function targetOf(element: NonNullable<ReturnType<FocusDoc["querySelector"]>>) {
  const candidate = element as Focusable;
  if (
    typeof candidate.matches === "function" &&
    !candidate.matches(FOCUSABLE) &&
    typeof candidate.querySelector === "function"
  ) {
    const nested = candidate.querySelector(FOCUSABLE);
    if (nested) {
      return nested;
    }
  }
  return element;
}

/**
 * Move the reader to the first invalid control. `data-field` is the contract
 * forms use; the `#field-<name>` lookup keeps older markup working. Returns
 * false when the error bag names a field that is not on screen, so the caller
 * can keep the summary as the fallback rather than silently doing nothing.
 */
export function focusFirstInvalid(
  doc: FocusDoc,
  errors: FieldError[],
  idPrefix = "field-",
  reducedMotion = false,
): boolean {
  for (const error of errors) {
    const element =
      doc.querySelector(`[data-field="${cssAttributeValue(error.field)}"]`) ??
      doc.querySelector(`#${idPrefix}${error.field}`);
    if (!element) {
      continue;
    }
    const target = targetOf(element);
    target.focus();
    target.scrollIntoView({ block: "center", behavior: reducedMotion ? "auto" : "smooth" });
    return true;
  }
  return false;
}
