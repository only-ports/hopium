<!-- Keys that let programs use the API. -->
<script lang="ts">
  import type { ProgramKey } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Confirm from "../parts/Confirm.svelte";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";

  const loading = new Task();
  const task = new Task();
  const removing = new Task();
  const levels = ["look", "access", "all"] as const;
  let list = $state.raw<ProgramKey[]>([]);
  let isOpen = $state(false);
  let secret = $state("");
  let gone = $state.raw<ProgramKey>();
  let isTried = $state(false);
  let form = $state({ name: "", level: "access" as ProgramKey["level"], group: "", until: "", code: "" });
  const groups = $derived(fleet.state?.groups ?? []);

  async function load() {
    const done = await loading.run(() => call("GET /keys"));
    if (done) list = done.value;
  }
  void load();

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!form.name.trim()) return;
    const done = await task.run(() => call("POST /keys", { body: { ...form, group: form.level === "access" ? form.group : "" } }));
    if (!done) return;
    secret = done.value.secret;
    await load();
  }

  const aboutOf = (k: ProgramKey) =>
    [t(`keys.${k.level}`), k.group && groups.find((g) => g.id === k.group)?.name, k.until && t("keys.until", { date: words.day(k.until) }), k.seen ? t("keys.seen", { time: words.moment(k.seen) }) : t("keys.never")].filter(Boolean).join(", ");
</script>

{#snippet actions()}<button class="button secondary" type="button" onclick={() => { form = { name: "", level: "access", group: "", until: "", code: "" }; [isTried, secret, task.problems, isOpen] = [false, "", [], true]; }}><Icon name="plus" />{t("keys.add")}</button>{/snippet}

<Section title={t("keys.title")} isFlush {actions}>
  <ul class="rows">
    {#each list as k (k.id)}
      <li class="row"><span class="row-main"><span class="row-title">{k.name}</span><span class="row-note">{aboutOf(k)}</span></span><button class="button quiet icon-only" type="button" aria-label="{t('delete')}: {k.name}" title={t("delete")} onclick={() => (gone = k)}><Icon name="trash" /></button></li>
    {:else}<li class="row muted">{t("keys.about")}</li>{/each}
  </ul>
</Section>
<Problems list={loading.problems} />

<Dialog bind:open={isOpen} title={t("keys.add")}>
  {#if secret}
    <div class="form"><p>{t("keys.once")}</p><CopyLine value={secret} label={t("keys.add")} isTall isMain /><div class="actions end"><button class="button secondary" type="button" onclick={() => (isOpen = false)}>{t("close")}</button></div></div>
  {:else}
    <form class="form" onsubmit={add} novalidate>
      <Field label={t("keys.name")} error={isTried && !form.name.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={form.name} />{/snippet}</Field>
      <Field label={t("keys.level")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.level}>{#each levels as l (l)}<option value={l}>{t(`keys.${l}`)}</option>{/each}</select>{/snippet}</Field>
      {#if form.level === "access" && groups.length > 1}
        <Field label={t("keys.group")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.group}><option value="">{t("keys.anyGroup")}</option>{#each groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select>{/snippet}</Field>
      {/if}
      <Field label={t("access.lastDay")} hint={t("access.lastDayHint")}>{#snippet children(field)}<input class="input date" type="date" {...field} bind:value={form.until} />{/snippet}</Field>
      <Field label={t("code.label")}>{#snippet children(field)}<input class="input mono code" autocomplete="one-time-code" {...field} bind:value={form.code} />{/snippet}</Field>
      <Problems list={task.problems} />
      <Submit {task} text={t("keys.add")} oncancel={() => (isOpen = false)} />
    </form>
  {/if}
</Dialog>

<Confirm bind:open={() => !!gone, () => (gone = undefined)} title={t("keys.delete", { name: gone?.name ?? "" })} text={t("keys.deleteAbout")} task={removing} run={async () => { await call("POST /keys/delete", { body: { id: gone!.id } }); await load(); }} />
