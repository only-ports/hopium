import { slide, type SlideParams } from "svelte/transition";

const isStill = matchMedia("(prefers-reduced-motion: reduce)");

/** How long something moves, or nothing for those who want no motion. */
export const time = (ms: number) => (isStill.matches ? 0 : ms);

/** A part of a page that opens and closes. */
export const unfold = (node: Element, params?: SlideParams) => slide(node, { duration: time(200), ...params });

/** Draws the next page over the last one where the browser can do it. */
export function turn(change: () => void) {
  if (isStill.matches || !document.startViewTransition || document.visibilityState !== "visible") change();
  else document.startViewTransition(change);
}
