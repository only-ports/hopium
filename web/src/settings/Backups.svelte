<!-- Encrypted copies of everything. -->
<script lang="ts">
  import type { Backup, Settings } from "../api.ts";
  import { call } from "../call.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { amount } from "../units.ts";
  import { t, words } from "../words.svelte.ts";

  let { settings, onchange }: { settings: Settings; onchange: () => Promise<void> } = $props();
  const LEAST = 10;
  const task = new Task();
  const making = new Task();
  const backups = $derived(settings.backups);
  let isPassword = $state(false);
  let taken = $state.raw<Backup>();
  let form = $state({ password: "", again: "", code: "" });
  let isTried = $state(false);
  const errors = $derived({ password: [...form.password].length < LEAST ? t("password.least", { count: LEAST }) : "", again: form.again !== form.password ? t("password.differs") : "" });

  function clear() {
    form = { password: "", again: "", code: "" };
    [isTried, task.problems] = [false, []];
  }

  async function savePassword(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (errors.password || errors.again) return;
    if (!(await task.run(() => call("POST /settings/backup-password", { body: { password: form.password, code: form.code } })))) return;
    isPassword = false;
    await onchange();
  }

  async function make() {
    await making.run(() => call("POST /settings/backup"));
    await onchange();
  }

  async function take(e: SubmitEvent) {
    e.preventDefault();
    const done = await task.run(() => call("POST /settings/take-backup", { body: { name: taken!.name, code: form.code } }));
    if (!done) return;
    const bytes = Uint8Array.from(atob(done.value.data), (c) => c.charCodeAt(0));
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([bytes], { type: "application/octet-stream" }));
    link.download = done.value.name;
    link.click();
    URL.revokeObjectURL(link.href);
    taken = undefined;
  }
</script>

{#snippet actions()}
  {#if backups.hasPassword}<button class="button secondary" type="button" disabled={making.busy} aria-busy={making.busy} onclick={make}>{#if making.busy}<Icon name="loader" />{/if}{t("backups.now")}</button>{/if}
  <button class="button secondary" type="button" onclick={() => { clear(); isPassword = true; }}>{t(backups.hasPassword ? "backups.change" : "backups.set")}</button>
{/snippet}

<Section title={t("backups.title")} isFlush {actions}>
  <ul class="rows">
    <li class="row muted">{t(backups.hasPassword ? "backups.on" : "backups.off")}</li>
    {#each backups.list as b (b.name)}
      <li class="row"><span class="row-main"><span class="row-title">{words.moment(b.at)}</span><span class="row-note">{amount(b.size)}</span></span><button class="button quiet" type="button" onclick={() => { clear(); taken = b; }}><Icon name="download" />{t("backups.take")}</button></li>
    {/each}
  </ul>
</Section>
<Problems list={making.problems} />

<Dialog bind:open={isPassword} title={t("backups.password")}>
  <form class="form" onsubmit={savePassword} novalidate>
    <Field label={t("backups.password")} hint={t("backups.passwordHint")} error={isTried ? errors.password : ""}>{#snippet children(field)}<input class="input" type="password" autocomplete="new-password" data-first {...field} bind:value={form.password} />{/snippet}</Field>
    <Field label={t("password.again")} error={isTried ? errors.again : ""}>{#snippet children(field)}<input class="input" type="password" autocomplete="new-password" {...field} bind:value={form.again} />{/snippet}</Field>
    <Field label={t("code.label")}>{#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" {...field} bind:value={form.code} />{/snippet}</Field>
    {#if backups.hasPassword}<p class="muted small">{t("backups.passwordAbout")}</p>{/if}
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (isPassword = false)} />
  </form>
</Dialog>

<Dialog bind:open={() => !!taken, () => (taken = undefined)} title={t("backups.takeTitle")}>
  <form class="form" onsubmit={take} novalidate>
    <p>{t("backups.takeAbout")}</p>
    <Field label={t("code.label")}>{#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" data-first {...field} bind:value={form.code} />{/snippet}</Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("backups.take")} oncancel={() => (taken = undefined)} />
  </form>
</Dialog>
