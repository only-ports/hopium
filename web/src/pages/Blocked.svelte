<!-- What to do when a network does not let phones in, from the simple to the hard. -->
<script lang="ts">
  import type { Entry, Server } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet, networksOf } from "../fleet.svelte.ts";
  import Callout from "../parts/Callout.svelte";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Info from "../parts/Info.svelte";
  import Port from "../parts/Port.svelte";
  import Problems from "../parts/Problems.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { server, bad, onport, onprotocol }: { server: Server; bad: Entry[]; onport: (e: Entry) => void; onprotocol: () => void } = $props();
  const task = new Task();
  let isOpen = $state(false);
  let address = $state("");
  let isNew = $state(true);

  async function move(e: SubmitEvent) {
    e.preventDefault();
    if (!address.trim()) return;
    // A machine that was never seen shows its fingerprint first.
    const body = { address: address.trim(), ssh: isNew ? "" : undefined, key: isNew ? "" : undefined };
    if (!(await task.run(() => call("PATCH /servers/{id}", { id: server.id, body })))) return;
    isOpen = false;
    await fleet.load();
    await fleet.look(server, true);
  }
</script>

<Callout level="warning">
  <p><b>{t(bad.length === server.entries.length ? "blocked.all" : "blocked.title")}</b> <Info text={t("blocked.about")} /></p>
  <div class="chips">{#each bad as e (e.id)}<span class="chip">{fleet.protocol(e.protocol)?.title}</span><Port port={e.port} networks={networksOf(server, e)} />{/each}</div>
  <div class="actions">
    <button class="button secondary" type="button" onclick={() => onport(bad[0])}>{t("blocked.port")}</button>
    <button class="button secondary" type="button" onclick={onprotocol}>{t("blocked.protocol")}</button>
    <button class="button secondary" type="button" onclick={() => { address = ""; isNew = true; task.problems = []; isOpen = true; }}>{t("blocked.address")}</button>
  </div>
</Callout>

<Dialog bind:open={isOpen} title={t("blocked.address")}>
  <form class="form" onsubmit={move} novalidate>
    <Field label={t("server.address")}>{#snippet children(field)}<input class="input" autocapitalize="off" spellcheck="false" data-first {...field} bind:value={address} />{/snippet}</Field>
    <label class="check-line"><input class="check" type="checkbox" bind:checked={isNew} /><span>{t("blocked.isNew")}</span></label>
    <p class="muted small">{t("blocked.move")}</p>
    {#if isNew}<CopyLine value={fleet.state?.allow ?? ""} label={t("command")} isTall />{/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (isOpen = false)} />
  </form>
</Dialog>
