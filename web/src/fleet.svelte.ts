import type { Entry, Look, Problem, Profile, Server, State } from "./api.ts";
import { call, Refusal } from "./call.ts";
import { session } from "./session.svelte.ts";
import type { Key } from "./words.svelte.ts";

/** A look at a server is good for this many seconds. */
const FRESH = 60;

/** Everything the panel knows: servers, access, protocols. */
class Fleet {
  state = $state.raw<State>();
  /** The panel has stopped answering, what is on the screen may be old. */
  isAway = $state(false);
  /** Servers that are being looked at now. */
  looking = $state<Record<string, boolean>>({});

  readonly servers = $derived(this.state?.servers ?? []);
  readonly profiles = $derived(this.state?.profiles ?? []);
  readonly isWorking = $derived(this.servers.some((s) => s.job?.state === "running" || s.job?.state === "queued"));

  #asked = 0;
  #shown = 0;

  async load() {
    const turn = ++this.#asked;
    try {
      const state = await call("GET /state");
      if (turn < this.#shown) return; // a later question has been answered already
      [this.#shown, this.state, this.isAway] = [turn, state, false];
    } catch (e) {
      if (!(e instanceof Refusal)) throw e;
      if (e.status === 401) return session.load();
      this.isAway = true;
    }
  }

  server = (id: string): Server | undefined => this.servers.find((s) => s.id === id);
  profile = (id: string): Profile | undefined => this.profiles.find((p) => p.id === id);
  protocol = (id: string) => this.state?.protocols.find((p) => p.id === id);

  /** Looks at a server, but not again when somebody has just done it. */
  async look(server: Server, isAsked = false) {
    const { id, look, job } = server;
    if (this.looking[id] || job?.state === "running") return;
    if (!isAsked && look && Date.now() / 1000 + session.ahead - look.at < FRESH) return;
    this.looking[id] = true;
    try {
      await call("GET /servers/{id}/look", { id });
    } catch (e) {
      if (!(e instanceof Refusal)) throw e;
    } finally {
      delete this.looking[id];
      await this.load();
    }
  }

  lookAtAll() {
    for (const server of this.servers) void this.look(server);
  }
}

export const fleet = new Fleet();

export type Health = { level: "good" | "warning" | "danger" | "off"; text: Key };

/** Phones of the network where the panel stands do not get through. */
export const isBad = (e: Entry) => e.check?.state === "silent" || e.check?.state === "freezes";

/** The site that clients of an entry name in TLS. It tells apart the entries of one port. */
export function siteAt(protocol: string, fields: Record<string, string>): string {
  const p = fleet.protocol(protocol);
  for (const name of p?.names ?? []) {
    const site = (fields[name] ?? p!.fields[name].default).trim();
    if (site) return site.toLowerCase();
  }
  return "";
}

/** Why two entries can not stand on one port: "port", or "site" when another site is enough. */
export function clash(a: string, b: string, siteA: string, siteB: string): "" | "port" | "site" {
  const [p, q] = [fleet.protocol(a), fleet.protocol(b)];
  if (!p || !q || p.network !== q.network) return "";
  // The gate has only one entry of its own on a port.
  if (!p.names.length || !q.names.length || (p.tellsList && q.tellsList)) return "port";
  return siteA && siteA === siteB ? "site" : "";
}

/** The entry that has the port in the second network of a protocol, so it goes without HTTP/3 there. */
export function rivalOf(server: Server, protocol: string, port: number, self?: Entry): Entry | undefined {
  const also = fleet.protocol(protocol)?.also;
  return also ? server.entries.find((e) => e.id !== self?.id && e.port === port && fleet.protocol(e.protocol)?.network === also) : undefined;
}

/** The entries that lose HTTP/3 when this protocol takes the port. */
export function losersOf(server: Server, protocol: string, port: number, self?: Entry): Entry[] {
  const network = fleet.protocol(protocol)?.network;
  return server.entries.filter((e) => e.id !== self?.id && e.port === port && fleet.protocol(e.protocol)?.also === network && hasAlso(e.protocol, e.fields));
}

/** Whether the owner wants HTTP/3. */
export function hasAlso(protocol: string, fields: Record<string, string>): boolean {
  const info = fleet.protocol(protocol);
  return !!info?.also && fields[info.alsoField] === "true";
}

/** What an entry listens in: TCP, UDP or both. */
export function networksOf(server: Server, e: Entry): string[] {
  const info = fleet.protocol(e.protocol);
  if (!info) return [];
  return hasAlso(e.protocol, e.fields) && !rivalOf(server, e.protocol, e.port, e) ? [info.network, info.also] : [info.network];
}

/** What a server is like, in one word. */
export function healthOf({ job, look, entries }: Server, isLooking = false): Health {
  if (job?.state === "running") return { level: "off", text: job.kind === "remove" ? "health.removing" : "health.installing" };
  if (!look) return { level: "off", text: isLooking ? "health.looking" : "health.unknown" };
  if (look.state === "unreachable") return { level: "danger", text: "health.unreachable" };
  if (look.state === "empty") return { level: "warning", text: "health.empty" };
  if (look.state === "stopped") return { level: "danger", text: "health.stopped" };
  if (look.problems.length) return { level: "warning", text: "health.trouble" };
  if (isWaiting(look)) return { level: "warning", text: "health.waiting" };
  if (look.state === "works" && entries.some(isBad)) return { level: "warning", text: "health.blocked" };
  if (look.advice.some((a) => a.code === "advice-firewall")) return { level: "warning", text: "health.closed" };
  if (look.advice.some(isBlocking)) return { level: "warning", text: "health.trouble" };
  return { level: "good", text: "health.works" };
}

/** Phones do not get in because of it, so it is more than an advice. */
export const isBlocking = (p: Problem) => p.code === "advice-port" || p.code === "advice-name";

/** Something in the settings has not come to the server yet. */
export const isWaiting = (look: Look | null) => !!look?.plan?.changes.length;

export const siteOf = (entry: Entry) => entry.fields.domain || entry.fields.site || entry.fields.server_name || "";

/** Why a profile can not connect, or that it can. */
export function accessOf(p: Profile): Health {
  if (p.off) return { level: "off", text: "access.off" };
  if (p.ended) return { level: "off", text: "access.ended" };
  if (p.spent) return { level: "warning", text: "access.spent" };
  return p.connected ? { level: "good", text: "access.used" } : { level: "off", text: "access.unused" };
}
