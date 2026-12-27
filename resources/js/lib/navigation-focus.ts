/**
 * Focus and announcement helpers for Inertia navigations.
 *
 * An Inertia visit swaps the page component but keeps the browser document, so
 * neither the focus ring nor the screen reader announcement moves on its own.
 * These helpers are dependency injected so a plain Bun test can drive them with
 * a fake document — there is no DOM test environment in this project.
 */

export const MAIN_CONTENT_ID = "main-content";

export const ROUTE_ANNOUNCER_ID = "route-announcer";

/** The smallest slice of an element the helpers touch. */
export interface FocusableElement {
  focus(): void;
  setAttribute(name: string, value: string): void;
  textContent?: string | null;
}

/** The smallest slice of `document.activeElement` the guard needs. */
export interface ActiveElementLike {
  tagName?: string;
  isContentEditable?: boolean;
  closest?(selector: string): unknown;
}

/** The smallest slice of `document` the helpers touch. */
export interface DocLike {
  getElementById(id: string): FocusableElement | null;
  activeElement?: ActiveElementLike | null;
}

export type NavigationType = "initial" | "visit" | "history" | string;

const EDITABLE_TAGS = new Set(["input", "textarea", "select"]);

function isFocusableElement(value: unknown): value is FocusableElement {
  if (!value || typeof value !== "object") {
    return false;
  }
  const candidate = value as Partial<FocusableElement>;
  return typeof candidate.focus === "function" && typeof candidate.setAttribute === "function";
}

function isEditableElement(element: ActiveElementLike | null | undefined): boolean {
  if (!element) {
    return false;
  }
  if (element.isContentEditable) {
    return true;
  }
  if (element.tagName && EDITABLE_TAGS.has(element.tagName.toLowerCase())) {
    return true;
  }
  if (typeof element.closest === "function") {
    try {
      return Boolean(element.closest("input, textarea, select, [contenteditable='true']"));
    } catch {
      return false;
    }
  }
  return false;
}

/**
 * Whether a navigation should move focus into the new page. Initial hydration
 * belongs to the browser, and a navigation triggered while typing must not pull
 * the cursor out of the field the user is still in.
 */
export function shouldManageRouteFocus(
  type: NavigationType | null | undefined,
  activeElement: ActiveElementLike | null | undefined,
): boolean {
  if (type === "initial") {
    return false;
  }
  return !isEditableElement(activeElement);
}

function headingIn(container: FocusableElement): FocusableElement | null {
  const candidate = container as FocusableElement & { querySelector?: (selector: string) => unknown };
  if (typeof candidate.querySelector !== "function") {
    return null;
  }
  const heading = candidate.querySelector("h1");
  return isFocusableElement(heading) ? heading : null;
}

/**
 * Move focus to the page heading inside the main landmark, falling back to the
 * landmark itself. Returns `false` when the layout has no main content (a bare
 * test page), never throws — a navigation must not fail because focus could not
 * be placed.
 */
export function focusMainContent(doc: DocLike): boolean {
  const main = doc.getElementById(MAIN_CONTENT_ID);
  if (!main) {
    return false;
  }
  const target = headingIn(main) ?? main;
  // Defensive: a page could render its own heading or landmark without
  // tabindex, and a programmatic focus on a non-focusable element is dropped.
  target.setAttribute("tabindex", "-1");
  target.focus();
  return true;
}

/**
 * Write the page name into the polite live region next to the skip link so a
 * screen reader hears the navigation.
 */
export function announce(doc: DocLike, text: string): boolean {
  const region = doc.getElementById(ROUTE_ANNOUNCER_ID);
  if (!region) {
    return false;
  }
  region.textContent = text;
  return true;
}

const TITLE_SUFFIX = /\s+[·-]\s+KinStack.*$/;

/**
 * Turn a document title into the announced page name: `"Projects · KinStack"`
 * and `"Projects - KinStack"` both become `"Projects"`, and a blank title
 * stays blank so the live region is never filled with a stray separator.
 */
export function pageAnnouncement(rawTitle: string): string {
  return rawTitle.replace(TITLE_SUFFIX, "").trim();
}
