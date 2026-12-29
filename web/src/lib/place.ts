const places = new Map<number, number>();
// Entries outlive a reload, so their numbers must not start over.
let newest = Date.now();

function entryNumber(): number {
  const known = history.state as { entry?: number } | null;
  if (known?.entry) return known.entry;
  newest += 1;
  history.replaceState({ entry: newest }, "");
  return newest;
}

/** Back and Forward return to where a page was scrolled; a page opened anew starts at its top. */
export function keepPlaces() {
  // The browser restores a place before the client has drawn the page, which can still be too short for it.
  history.scrollRestoration = "manual";
  let entry = entryNumber();
  window.addEventListener("scroll", () => places.set(entry, window.scrollY), { passive: true });
  window.addEventListener("hashchange", () => {
    entry = entryNumber();
    const top = places.get(entry) ?? 0;
    requestAnimationFrame(() => window.scrollTo(0, top));
  });
}
