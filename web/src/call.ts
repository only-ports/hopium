import type { Calls, Failure, Problem } from "./api.ts";

/** The panel has said no, or has not answered at all: then the status is 0. */
export class Refusal extends Error {
  constructor(
    readonly status: number,
    readonly problems: Problem[],
    /** Seconds until the next try makes sense. */
    readonly pause = 0,
  ) {
    super(problems[0]?.code ?? String(status));
  }
}

type Options<Path extends keyof Calls> = {
  /** Replace {id} and {entry} in the path. */
  id?: string;
  entry?: string;
  query?: Record<string, string>;
  signal?: AbortSignal;
} & (Calls[Path]["in"] extends null ? { body?: undefined } : { body: Calls[Path]["in"] });

export async function call<Path extends keyof Calls>(path: Path, ...[options]: Calls[Path]["in"] extends null ? [Options<Path>?] : [Options<Path>]): Promise<Calls[Path]["out"]> {
  const [method, pattern] = path.split(" ");
  const { id = "", entry = "", query, signal, body } = options ?? {};
  let url = "/api/v1" + pattern.replace("{id}", encodeURIComponent(id)).replace("{entry}", encodeURIComponent(entry));
  if (query) url += "?" + new URLSearchParams(query);
  let answer: Response;
  try {
    answer = await fetch(url, { method, signal, headers: body ? { "Content-Type": "application/json" } : {}, body: body ? JSON.stringify(body) : undefined });
  } catch (e) {
    if (signal?.aborted) throw e;
    throw new Refusal(0, [{ code: "panel-away" }]);
  }
  const data = await answer.json().catch(() => undefined);
  if (answer.ok) return data;
  const { problems, pause } = (data ?? {}) as Partial<Failure>;
  throw new Refusal(answer.status, problems?.length ? problems : [{ code: "panel-away" }], pause);
}
