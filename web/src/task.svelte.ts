import { untrack } from "svelte";
import type { Problem } from "./api.ts";
import { Refusal } from "./call.ts";
import { session } from "./session.svelte.ts";

/** Something the panel was asked for: whether it is on its way and what went wrong. */
export class Task {
  busy = $state(false);
  problems = $state<Problem[]>([]);
  /** Seconds that the panel wants to have peace, after many wrong passwords. */
  pause = $state(0);

  /** Returns undefined when it did not work. */
  async run<T>(work: () => Promise<T>): Promise<{ value: T } | undefined> {
    // Started by an effect, it must not start that effect again when it ends.
    if (untrack(() => this.busy)) return;
    this.busy = true;
    this.problems = [];
    try {
      return { value: await work() };
    } catch (e) {
      if (!(e instanceof Refusal)) throw e;
      if (e.status === 401) await session.load();
      this.problems = e.problems;
      if (e.pause) this.#wait(e.pause);
    } finally {
      this.busy = false;
    }
  }

  #wait(seconds: number) {
    this.pause = seconds;
    const timer = setInterval(() => {
      this.pause--;
      this.problems = this.pause ? [{ code: "too-many-tries", values: { seconds: String(this.pause) } }] : [];
      if (!this.pause) clearInterval(timer);
    }, 1000);
  }
}
