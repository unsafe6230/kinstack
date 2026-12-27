/** The media query that reports the user's reduced-motion preference. */
export const REDUCED_MOTION_QUERY = "(prefers-reduced-motion: reduce)";

/** The piece of `window.matchMedia` this module needs, kept structural so a
 *  test can pass a plain object instead of a browser. */
export interface MotionQuery {
  matches: boolean;
}

export interface MatchMediaLike {
  matchMedia(query: string): MotionQuery;
}

/** Whether the environment asks for reduced motion. A missing environment (SSR)
 *  or a `matchMedia` that throws means "no preference", not "reduce". */
export function prefersReducedMotion(env: MatchMediaLike | null | undefined): boolean {
  if (!env) {
    return false;
  }
  try {
    return env.matchMedia(REDUCED_MOTION_QUERY).matches;
  } catch {
    return false;
  }
}

/** Page transitions animate, so they are off for anyone who asked for less motion. */
export function viewTransitionEnabled(env: MatchMediaLike | null | undefined): boolean {
  return !prefersReducedMotion(env);
}
