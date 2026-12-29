// Every page has an address, so "back", a bookmark and a new tab work.
const read = () => location.pathname.split("/").filter(Boolean).map(decodeURIComponent);

class Router {
  parts = $state(read());

  constructor() {
    addEventListener("popstate", () => (this.parts = read()));
    addEventListener("click", (e) => {
      const link = (e.target as Element).closest?.("a");
      if (!link || link.target || link.download || link.origin !== location.origin || e.defaultPrevented) return;
      if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      e.preventDefault();
      this.go(link.pathname + link.hash);
    });
  }

  go(path: string) {
    if (path !== location.pathname + location.hash) history.pushState(null, "", path);
    this.parts = read();
    scrollTo(0, 0);
  }

  /** "Back" must not lead to a page that is gone. */
  replace(path: string) {
    history.replaceState(null, "", path);
    this.parts = read();
  }
}

export const router = new Router();
