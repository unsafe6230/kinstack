import { describe, expect, test } from "bun:test";

import { createPendingTracker } from "./usePageVisit";

describe("page visit pending tracker", () => {
  test("a single visit is pending from start until finish", () => {
    const tracker = createPendingTracker();
    expect(tracker.isPending()).toBe(false);

    tracker.mark();
    expect(tracker.isPending()).toBe(true);

    tracker.release();
    expect(tracker.isPending()).toBe(false);
  });

  test("two overlapping visits stay pending until both finish", () => {
    const tracker = createPendingTracker();
    tracker.mark();
    tracker.mark();

    tracker.release();
    expect(tracker.isPending()).toBe(true);

    tracker.release();
    expect(tracker.isPending()).toBe(false);
  });

  test("an extra release never pushes the count below zero", () => {
    const tracker = createPendingTracker();
    tracker.mark();
    tracker.release();
    tracker.release();
    tracker.release();
    expect(tracker.isPending()).toBe(false);

    // A later visit still starts from zero instead of a negative counter.
    tracker.mark();
    expect(tracker.isPending()).toBe(true);
    tracker.release();
    expect(tracker.isPending()).toBe(false);
  });

  test("a visit that errors then finishes is released once", () => {
    // Inertia reports `error` and then `finish` for the same failed visit.
    const tracker = createPendingTracker();
    tracker.mark();
    tracker.release(); // error
    tracker.release(); // finish
    expect(tracker.isPending()).toBe(false);

    tracker.mark();
    expect(tracker.isPending()).toBe(true);
    tracker.release();
    expect(tracker.isPending()).toBe(false);
  });
});
