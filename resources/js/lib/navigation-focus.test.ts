import { describe, expect, test } from "bun:test";

import {
  announce,
  focusMainContent,
  MAIN_CONTENT_ID,
  pageAnnouncement,
  ROUTE_ANNOUNCER_ID,
  shouldManageRouteFocus,
  type ActiveElementLike,
  type DocLike,
  type FocusableElement,
} from "./navigation-focus";

function fakeElement(querySelector?: (selector: string) => FocusableElement | null) {
  const calls = { focus: 0 };
  const attributes: Record<string, string> = {};
  const element: FocusableElement & { querySelector?: (selector: string) => FocusableElement | null } = {
    textContent: "" as string | null,
    focus(): void {
      calls.focus += 1;
    },
    setAttribute(name: string, value: string): void {
      attributes[name] = value;
    },
    querySelector,
  };
  return { calls, attributes, element };
}

function fakeDocument(
  elements: Record<string, FocusableElement>,
  activeElement: ActiveElementLike | null = null,
): DocLike {
  return { getElementById: (id: string) => elements[id] ?? null, activeElement };
}

describe("focus main content", () => {
  test("focuses the main landmark and marks it focusable when there is no heading", () => {
    const main = fakeElement();
    const doc = fakeDocument({ [MAIN_CONTENT_ID]: main.element });

    expect(focusMainContent(doc)).toBe(true);
    expect(main.calls.focus).toBe(1);
    expect(main.attributes.tabindex).toBe("-1");
  });

  test("prefers the page heading inside the landmark", () => {
    const heading = fakeElement();
    const main = fakeElement(() => heading.element);
    const doc = fakeDocument({ [MAIN_CONTENT_ID]: main.element });

    expect(focusMainContent(doc)).toBe(true);
    expect(heading.calls.focus).toBe(1);
    expect(heading.attributes.tabindex).toBe("-1");
    expect(main.calls.focus).toBe(0);
  });

  test("a page without main content reports failure instead of throwing", () => {
    expect(focusMainContent(fakeDocument({}))).toBe(false);
  });
});

describe("route focus guard", () => {
  test("skips the initial load so the browser keeps its own focus", () => {
    expect(shouldManageRouteFocus("initial", null)).toBe(false);
  });

  test("manages focus after client visits and history navigation", () => {
    expect(shouldManageRouteFocus("visit", null)).toBe(true);
    expect(shouldManageRouteFocus("history", null)).toBe(true);
  });

  test("does not steal focus from a form field", () => {
    expect(shouldManageRouteFocus("visit", { tagName: "INPUT" })).toBe(false);
    expect(shouldManageRouteFocus("visit", { tagName: "textarea" })).toBe(false);
    expect(shouldManageRouteFocus("visit", { tagName: "SELECT" })).toBe(false);
    expect(shouldManageRouteFocus("visit", { isContentEditable: true })).toBe(false);
    expect(shouldManageRouteFocus("visit", { tagName: "DIV", closest: () => ({}) })).toBe(false);
  });

  test("moves focus from a link or button that started the visit", () => {
    expect(shouldManageRouteFocus("visit", { tagName: "A" })).toBe(true);
    expect(shouldManageRouteFocus("visit", { tagName: "BUTTON" })).toBe(true);
  });
});

describe("route announcement", () => {
  test("writes the page name into the live region", () => {
    const region = fakeElement();
    const doc = fakeDocument({ [ROUTE_ANNOUNCER_ID]: region.element });

    expect(announce(doc, "Projects")).toBe(true);
    expect(region.element.textContent).toBe("Projects");
  });

  test("a missing live region reports failure", () => {
    expect(announce(fakeDocument({}), "Projects")).toBe(false);
  });
});

describe("page announcement text", () => {
  test("drops the middle dot suffix", () => {
    expect(pageAnnouncement("Projects · KinStack")).toBe("Projects");
  });

  test("drops the hyphen suffix", () => {
    expect(pageAnnouncement("Projects - KinStack")).toBe("Projects");
  });

  test("an empty title announces nothing", () => {
    expect(pageAnnouncement("  ")).toBe("");
  });

  test("a title without the suffix is only trimmed", () => {
    expect(pageAnnouncement("  Projects  ")).toBe("Projects");
  });
});
