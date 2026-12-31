// Where the boxes and lines of the picture of the traffic stand. Lines lie side by side where they meet a box, and one that
// passes a column without stopping there gets a place of its own in it, so nothing goes through a box.

export type Edge = { from: string; to: string; bytes: number };
export type Box = { id: string; x: number; y: number };
export type Line = Edge & { path: string; thick: number };

export const HIGH = 40;
const [GAP, LANE, BOTTOM] = [24, 18, 8];
/** The lines at one side of a box take not more than this. */
const SIDE = HIGH / 2;
const LEAST = 2;

type Spot = { x: number; y: number; high: number };

/** `columns` are the boxes from left to right. */
export function layout(columns: string[][], edges: Edge[], width: number, box: number): { boxes: Box[]; lines: Line[]; height: number } {
  const place = new Map(columns.flatMap((c, i) => c.map((id) => [id, i] as const)));
  const known = edges.filter((e) => place.has(e.from) && place.has(e.to));
  const laneOf = (e: Edge, column: number) => `${e.from}>${e.to}@${column}`;
  // Lanes stand below the boxes.
  const slots: { id: string; high: number }[][] = columns.map((c) => c.map((id) => ({ id, high: HIGH })));
  for (const e of known) for (let c = place.get(e.from)! + 1; c < place.get(e.to)!; c++) slots[c].push({ id: laneOf(e, c), high: LANE });
  const highOf = (column: { high: number }[]) => column.reduce((sum, s) => sum + s.high, 0) + GAP * Math.max(0, column.length - 1);
  const inner = Math.max(HIGH, ...slots.map(highOf));
  const spots = new Map<string, Spot>();
  slots.forEach((column, i) => {
    let y = (inner - highOf(column)) / 2 + BOTTOM;
    for (const s of column) {
      spots.set(s.id, { x: columns.length > 1 ? (i * (width - box)) / (columns.length - 1) : 0, y, high: s.high });
      y += s.high + GAP;
    }
  });
  const middle = (id: string) => spots.get(id)!.y + spots.get(id)!.high / 2;

  const isBack = (e: Edge) => place.get(e.to)! <= place.get(e.from)!;
  const sides = new Map<string, { edge: Edge; towards: number }[]>();
  const meet = (side: string, edge: Edge, towards: number) => sides.set(side, [...(sides.get(side) ?? []), { edge, towards }]);
  for (const e of known) {
    const [a, b] = [place.get(e.from)!, place.get(e.to)!];
    if (isBack(e)) {
      meet(`${e.from} out`, e, middle(e.to));
      meet(`${e.to} out`, e, middle(e.from));
    } else {
      meet(`${e.from} out`, e, middle(b > a + 1 ? laneOf(e, a + 1) : e.to));
      meet(`${e.to} in`, e, middle(b > a + 1 ? laneOf(e, b - 1) : e.from));
    }
  }
  const most = Math.max(1, ...[...sides.values()].map((side) => side.reduce((sum, x) => sum + x.edge.bytes, 0)));
  const thick = (e: Edge) => (e.bytes ? Math.max(LEAST, (e.bytes / most) * SIDE) : 1);
  // Where in a side a line begins or ends.
  const at = new Map<string, number>();
  for (const [side, list] of sides) {
    list.sort((a, b) => a.towards - b.towards);
    const sum = list.reduce((all, x) => all + thick(x.edge), 0);
    const gap = list.length > 1 ? Math.min(3, (HIGH - 6 - sum) / (list.length - 1)) : 0;
    let y = middle(side.slice(0, side.lastIndexOf(" "))) - (sum + gap * (list.length - 1)) / 2;
    for (const { edge } of list) {
      at.set(`${side} ${edge.from}>${edge.to}`, y + thick(edge) / 2);
      y += thick(edge) + gap;
    }
  }

  const round = (n: number) => Math.round(n * 10) / 10;
  const curve = (x1: number, y1: number, x2: number, y2: number) => `C${round((x1 + x2) / 2)} ${round(y1)} ${round((x1 + x2) / 2)} ${round(y2)} ${round(x2)} ${round(y2)}`;
  const lines = known.map((e): Line => {
    const key = `${e.from}>${e.to}`;
    const [a, b] = [spots.get(e.from)!, spots.get(e.to)!];
    let [x, y] = [a.x + box, at.get(`${e.from} out ${key}`)!];
    let path = `M${round(x)} ${round(y)}`;
    if (isBack(e)) {
      // To a server of the same column or an earlier one: around on the right side of both.
      const [end, side] = [b.x + box, at.get(`${e.to} out ${key}`)!];
      const out = Math.max(x, end) + Math.min(44, 16 + Math.abs(side - y) / 3);
      return { ...e, thick: thick(e), path: `${path}C${round(out)} ${round(y)} ${round(out)} ${round(side)} ${round(end)} ${round(side)}` };
    }
    for (let c = place.get(e.from)! + 1; c < place.get(e.to)!; c++) {
      const lane = spots.get(laneOf(e, c))!;
      const level = lane.y + lane.high / 2;
      path += `${curve(x, y, lane.x, level)}H${round(lane.x + box)}`;
      [x, y] = [lane.x + box, level];
    }
    return { ...e, thick: thick(e), path: path + curve(x, y, b.x, at.get(`${e.to} in ${key}`)!) };
  });
  return { boxes: columns.flat().map((id) => ({ id, x: spots.get(id)!.x, y: spots.get(id)!.y })), lines, height: inner + 2 * BOTTOM };
}
