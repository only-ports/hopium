<!-- What the servers do not know yet: a bar at the bottom of every page and the window behind it. -->
<script lang="ts">
  import type { Waiting } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { toasts } from "../toasts.svelte.ts";
  import { t } from "../words.svelte.ts";
  import ChangeList from "./ChangeList.svelte";
  import JobLog from "./JobLog.svelte";

  const task = new Task();
  const undoing = new Task();
  let isOpen = $state(false);
  let opened = 0;
  /** What was on the screen when it was applied: afterwards nothing waits, but the window still tells how it goes. */
  let shown = $state.raw<Waiting[]>([]);
  let mark = "";
  let isStarted = $state(false);

  const waiting = $derived(fleet.state?.waiting ?? []);
  const count = $derived(waiting.reduce((sum, w) => sum + w.changes.length, 0));
  const jobs = $derived(shown.map((w) => fleet.server(w.server)?.job));
  const isRunning = $derived(isStarted && jobs.some((j) => j?.state === "running" || j?.state === "queued"));
  const isFailed = $derived(isStarted && !isRunning && jobs.some((j) => j?.state === "failed"));
  const isDone = $derived(isStarted && !isRunning && !isFailed);

  function open() {
    [shown, mark, isStarted, task.problems, undoing.problems, opened, isOpen] = [waiting, fleet.state!.mark, false, [], [], performance.now(), true];
  }

  async function apply(e: SubmitEvent) {
    e.preventDefault();
    // This button stands where the one that has opened the window was: a double click must not reach it.
    if (performance.now() - opened < 500) return;
    if (isFailed) return open();
    if (await task.run(() => call("POST /apply", { body: { mark } }))) isStarted = true;
    await fleet.load();
  }

  async function undo() {
    if (!(await undoing.run(() => call("POST /versions/back", { body: { id: "" } })))) return;
    isOpen = false;
    await fleet.load();
    toasts.show(t("changes.undone"));
  }

  const words = { queued: "changes.queued", running: "changes.running", done: "changes.done", failed: "changes.didNot" } as const;
  $effect(() => {
    if (isDone && isOpen) {
      const timer = setTimeout(() => (isOpen = false), 1500);
      return () => clearTimeout(timer);
    }
  });
</script>

{#if count && !isOpen && !fleet.isWorking}
  <div class="changes-bar" role="region" aria-label={t("changes.title")}>
    <span><b>{t("changes.count", { count })}</b> <span class="muted">{t("changes.servers", { count: waiting.length })}</span></span>
    <button class="button primary" type="button" onclick={open}>{t("changes.see")}</button>
  </div>
{/if}

<Dialog bind:open={isOpen} title={isRunning ? t("changes.applying") : isFailed ? t("changes.failed") : t("changes.title")} isWide>
  <form class="form" onsubmit={apply}>
    {#each shown as w (w.server)}
      {const server = $derived(fleet.server(w.server))}
      {const job = $derived(isStarted ? server?.job : undefined)}
      <section class="change-server">
        <h3 class="change-head"><b>{server?.name}</b>
          {#if isStarted}
            {const state = $derived(job?.state ?? "done")}
            <span class={["status", { danger: state === "failed", off: state === "queued" }]}>{#if state === "running"}<span class="waiting"><Icon name="loader" size={14} /></span>{:else if state === "failed"}<Icon name="error" size={14} />{:else if state === "done"}<Icon name="check" size={14} />{/if}{t(words[state])}</span>
          {:else if w.cut}<span class="muted small">{t("plan.cut", { count: w.cut })}</span>{/if}
        </h3>
        {#if job?.steps.length && (job.state === "running" || job.state === "failed")}<JobLog {job} />{/if}
        {#if job?.state === "failed"}<Problems list={job.problems} />{:else if !isStarted}<ChangeList list={w.changes} {server} />{/if}
      </section>
    {/each}
    {#if !isStarted}<p class="muted small">{t("changes.about")}</p>{/if}
    <Problems list={[...task.problems, ...undoing.problems]} />
    {#if !isStarted || isFailed}
      <div class="actions between">
        {#if fleet.state?.canUndo}<button class="button danger" type="button" disabled={undoing.busy || task.busy} onclick={undo}>{t("changes.undoAll")}</button>{/if}
        <Submit {task} text={isFailed ? t("retry") : t("plan.apply")} oncancel={() => (isOpen = false)} />
      </div>
    {:else if isRunning}
      <div class="actions end"><button class="button secondary" type="button" onclick={() => (isOpen = false)}>{t("changes.close")}</button></div>
    {/if}
  </form>
</Dialog>
