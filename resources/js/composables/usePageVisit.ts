import { router } from "@inertiajs/vue3";
import { getCurrentInstance, onScopeDispose, onUnmounted, ref, type Ref } from "vue";

/**
 * A filtered table stays on screen while Inertia fetches the next page of rows.
 * Without a pending flag the old rows keep rendering and nothing tells the user
 * that a request is in flight. Every table binds `:loading="pending"` from this
 * composable, so the table area shows its own busy state during a visit.
 */
export interface PendingTracker {
  /** Record one more visit in flight. */
  mark(): void;
  /** Record one visit as finished; never counts below zero. */
  release(): void;
  /** True while at least one visit is in flight. */
  isPending(): boolean;
}

/**
 * The counting core, free of Vue and Inertia so it can be tested directly.
 * Visits overlap (a filter click while a reload is still running), and Inertia
 * reports both `error` and `finish` for a failed visit, so the tracker counts
 * instead of keeping a single boolean.
 */
export function createPendingTracker(): PendingTracker {
  let inFlight = 0;
  return {
    mark() {
      inFlight += 1;
    },
    release() {
      if (inFlight > 0) {
        inFlight -= 1;
      }
    },
    isPending() {
      return inFlight > 0;
    },
  };
}

export interface PageVisit {
  pending: Ref<boolean>;
}

type RouterSubscribe = (event: string, listener: () => void) => () => void;

// `router.on` is generic over the event name. Inertia 3 no longer types the
// legacy `invalid` event, but it still fires it, so subscriptions go through
// this narrow signature instead of widening every call site.
const subscribe = router.on.bind(router) as unknown as RouterSubscribe;

const START_EVENTS = ["start"] as const;
const END_EVENTS = ["finish", "error", "invalid", "cancel"] as const;

// Keyed by component instance so a second `usePageVisit()` in the same
// component shares one ref and one set of listeners instead of double-counting.
const states = new WeakMap<object, PageVisit>();

function createState(owner: object | null): PageVisit {
  const instance = getCurrentInstance();
  const tracker = createPendingTracker();
  const pending = ref(false);
  const sync = () => {
    pending.value = tracker.isPending();
  };
  const unsubscribers = START_EVENTS.map((event) =>
    subscribe(event, () => {
      tracker.mark();
      sync();
    }),
  ).concat(
    END_EVENTS.map((event) =>
      subscribe(event, () => {
        tracker.release();
        sync();
      }),
    ),
  );

  const state: PageVisit = { pending };
  let disposed = false;
  const dispose = () => {
    if (disposed) {
      return;
    }
    disposed = true;
    for (const unsubscribe of unsubscribers) {
      unsubscribe();
    }
    unsubscribers.length = 0;
    if (owner) {
      states.delete(owner);
    }
  };

  if (owner) {
    states.set(owner, state);
  }
  if (instance) {
    // `onScopeDispose` covers effect scopes; `onUnmounted` covers an unmount
    // that happens without disposing the scope. `dispose` is idempotent.
    onScopeDispose(dispose);
    onUnmounted(dispose);
  }
  return state;
}

/**
 * `pending` is true from a visit's `start` until its terminal event. Call it in
 * setup: the listeners are torn down with the component's effect scope.
 */
export function usePageVisit(): PageVisit {
  const instance = getCurrentInstance();
  const owner = instance ? (instance.proxy ?? instance) : null;
  if (owner) {
    const existing = states.get(owner);
    if (existing) {
      return existing;
    }
  }
  return createState(owner);
}
