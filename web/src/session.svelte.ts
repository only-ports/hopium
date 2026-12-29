import type { Session } from "./api.ts";
import { call, Refusal } from "./call.ts";
import { words } from "./words.svelte.ts";

class Door {
  now = $state.raw<Session>();
  /** Why there is no session: the panel is off, or it does not open at this address. */
  trouble = $state<"away" | "address">();
  /** By how many seconds the clock of the panel is ahead of the one here. */
  ahead = $state(0);

  async load() {
    try {
      this.enter(await call("GET /session"));
    } catch (e) {
      if (!(e instanceof Refusal)) throw e;
      this.trouble = e.problems[0].code === "address-foreign" ? "address" : "away";
    }
  }

  enter(session: Session) {
    this.trouble = undefined;
    this.now = session;
    this.ahead = session.clock - Math.round(Date.now() / 1000);
    if (session.stage === "in") words.know(session.language);
  }
}

export const session = new Door();
