<!-- What will change on a server, and the one button that does it. -->
<script lang="ts">
  import { untrack } from "svelte";
  import type { Change, Plan, Server } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";

  let { server, open = $bindable() }: { server: Server; open: boolean } = $props();
  const task = new Task();
  // The plan stays the one that was looked at, even when a fresh look comes meanwhile.
  let plan = $state.raw<Plan | null>();
  let opened = 0;

  $effect(() => {
    if (!open) return;
    opened = performance.now();
    plan = untrack(() => server.look?.plan);
  });

  const signs = { "+": "plan.new", "-": "plan.gone", "~": "plan.changed" } as const;

  /** An entry that is on its way out is not among the entries any more, but its id tells the protocol. */
  const titleOf = (id: string) => fleet.protocol(server.entries.find((e) => e.id === id)?.protocol ?? id)?.title ?? id;

  function nameOf(c: Change) {
    if (c.kind === "settings" || c.kind === "keys" || c.kind === "lists") return t(`plan.${c.kind}`);
    const title = c.kind === "entry" ? titleOf(c.name) : c.name;
    const name = c.kind === "program" ? title : `${t(`plan.${c.kind}`)} ${title}`;
    return c.port ? `${name}, ${t("entry.port", { port: c.port })}` : name;
  }

  async function apply(e: SubmitEvent) {
    e.preventDefault();
    // This button stands where the one that has opened the window was: a double click must not reach it.
    if (!plan || performance.now() - opened < 500) return;
    const { id } = plan;
    if (await task.run(() => call("POST /servers/{id}/apply", { id: server.id, body: { plan: id } }))) open = false;
    await fleet.load();
  }
</script>

<Dialog bind:open title={t("plan.title", { name: server.name })} isWide>
  {#if plan}
    <form class="form" onsubmit={apply}>
      <ul class="changes">
        {#each plan.changes as change, i (i)}
          <li class="change">
            <span class="tag">{t(signs[change.action])}</span>
            <span><b>{nameOf(change)}</b>{#each change.details as detail, n (n)}<span class="muted small">{words.problem(detail)}</span>{/each}</span>
          </li>
        {/each}
      </ul>
      <p class="muted small">{plan.cut ? t("plan.cut", { count: plan.cut }) : t("plan.noCut")} {t("plan.back")}</p>
      <Problems list={task.problems} />
      <Submit {task} text={t("plan.apply")} oncancel={() => (open = false)} />
    </form>
  {/if}
</Dialog>
