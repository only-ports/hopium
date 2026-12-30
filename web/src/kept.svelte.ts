import type { Link, ProgramKey, Settings, Traffic } from "./api.ts";
import { call, Refusal } from "./call.ts";

/** What pages have shown already, or are about to show. A page opens with it as a whole and asks for fresh numbers then. */
class Kept {
  settings = $state.raw<Settings>();
  keys = $state.raw<ProgramKey[]>();
  /** By the number of days. */
  traffic = $state.raw<Record<number, Traffic>>({});
  /** By the id of a profile. */
  links = $state.raw<Record<string, Link[]>>({});

  /** Asks ahead for what a section needs. A page that is really opened tells about its troubles itself. */
  async #ahead(work: () => Promise<void>) {
    try {
      await work();
    } catch (e) {
      if (!(e instanceof Refusal)) throw e;
    }
  }

  begin() {
    void this.#ahead(this.readSettings);
    void this.#ahead(this.readKeys);
  }

  readSettings = async () => {
    this.settings = await call("GET /settings");
  };

  readKeys = async () => {
    this.keys = await call("GET /keys");
  };

  readTraffic = async (days: number) => {
    const now = await call("GET /traffic", { query: { days: String(days) } });
    this.traffic = { ...this.traffic, [days]: now };
  };

  readLinks = async (id: string) => {
    const now = await call("GET /profiles/{id}/links", { id });
    this.links = { ...this.links, [id]: now };
  };

  /** The pointer is over a profile, so it is likely to be opened. */
  expect(id: string) {
    if (!this.links[id]) void this.#ahead(() => this.readLinks(id));
  }
}

export const kept = new Kept();
