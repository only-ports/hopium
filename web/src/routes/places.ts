/** Changes of the places of a route. They give new places and leave the old ones alone. */
type Places = string[][];

export const without = (places: Places, server: string): Places => places.map((p) => p.filter((s) => s !== server)).filter((p) => p.length);

export const insertAt = (places: Places, gap: number, place: string[]): Places => [...places.slice(0, gap), place, ...places.slice(gap)];

export const addSpare = (places: Places, at: number, server: string): Places => places.map((p, i) => (i === at ? [...p, server] : p));

/** A main server and a spare one change their order. */
export function moveSpare(places: Places, server: string, by: number): Places {
  return places.map((p) => {
    const at = p.indexOf(server);
    if (at < 0 || !p[at + by]) return p;
    const next = [...p];
    [next[at], next[at + by]] = [next[at + by], next[at]];
    return next;
  });
}

export const makeMain = (places: Places, server: string): Places => places.map((p) => (p.includes(server) ? [server, ...p.filter((s) => s !== server)] : p));

export function movePlace(places: Places, at: number, by: number): Places {
  const next = [...places];
  [next[at], next[at + by]] = [next[at + by], next[at]];
  return next;
}

export function setApart(places: Places, server: string): Places {
  const at = places.findIndex((p) => p.includes(server));
  return insertAt(without(places, server), at + 1, [server]);
}

/** A server leaves its place and becomes a spare for another one. */
export const makeSpare = (places: Places, server: string, of: string): Places => without(places, server).map((p) => (p.includes(of) ? [...p, server] : p));
