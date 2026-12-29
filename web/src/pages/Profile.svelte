<!-- What one person has: links, files for phones, and what can be done with them. -->
<script lang="ts">
  import type { Access, Link, Problem, ProfileEdit } from "../api.ts";
  import { call } from "../call.ts";
  import { accessOf, fleet } from "../fleet.svelte.ts";
  import CopyLine from "../parts/CopyLine.svelte";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Qr from "../parts/Qr.svelte";
  import Section from "../parts/Section.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";
  import PhoneFile from "./PhoneFile.svelte";

  let { id }: { id: string } = $props();
  const profile = $derived(fleet.profile(id)!);
  const loading = new Task();
  const task = new Task();
  let links = $state.raw<Link[]>([]);
  /** It is written down, but some servers do not know it yet. */
  let waits = $state.raw<Problem[]>([]);
  let dialog = $state<"edit" | "replace" | "delete">();
  let form = $state({ name: "", until: "" });

  async function load() {
    const done = await loading.run(() => call("GET /profiles/{id}/links", { id }));
    if (done) links = done.value;
  }
  void load();

  async function change(work: () => Promise<Access>) {
    const done = await task.run(work);
    if (!done) return false;
    waits = done.value.problems;
    dialog = undefined;
    return true;
  }

  async function edit(body: ProfileEdit) {
    if (await change(() => call("PATCH /profiles/{id}", { id, body }))) await fleet.load();
  }

  function open(which: typeof dialog) {
    task.problems = [];
    form = { name: profile.name, until: profile.until };
    dialog = which;
  }

  function save(e: SubmitEvent) {
    e.preventDefault();
    const name = form.name.trim();
    void edit({ name: name === profile.name ? undefined : name, until: form.until === profile.until ? undefined : form.until });
  }

  async function replace(e: SubmitEvent) {
    e.preventDefault();
    if (!(await change(() => call("POST /profiles/{id}/replace", { id })))) return;
    await fleet.load();
    await load();
  }

  async function remove(e: SubmitEvent) {
    e.preventDefault();
    if (!(await change(() => call("DELETE /profiles/{id}", { id })))) return;
    router.replace("/access");
    await fleet.load();
  }
</script>

{#snippet status()}<Status health={accessOf(profile)} />{/snippet}
{#snippet actions()}
  <button class="button secondary" type="button" disabled={task.busy} aria-busy={task.busy && !dialog} onclick={() => edit({ off: !profile.off })}>{#if task.busy && !dialog}<Icon name="loader" />{/if}{t(profile.off ? "access.turnOn" : "access.turnOff")}</button>
  <button class="button secondary" type="button" onclick={() => open("edit")}><Icon name="edit" />{t("edit")}</button>
{/snippet}

<Page title={profile.name} back={{ label: t("access.title"), href: "/access" }} {status} {actions}>
  <Problems list={waits} level="warning" />
  {#if !dialog}<Problems list={task.problems} />{/if}
  {#if profile.until && !profile.ended}<p class="muted">{t("access.until", { date: words.day(profile.until) })}</p>{/if}
  {#if profile.off || profile.ended}<p class="muted">{t("access.notNow")}</p>{/if}
  <Problems list={loading.problems} />
  {#if !fleet.servers.length}<NoServers />{/if}
  {#each links as link (link.title)}
    <Section title={link.title}>
      {#if link.qr}
        <div class="link-block">
          <Qr code={link.qr} label={t("access.qr")} />
          <div class="stack">
            <p>{t("access.scan", { apps: (fleet.protocol(link.protocol)?.apps ?? []).join(", ") })}</p>
            <CopyLine value={link.text} label={link.title} />
            <p class="muted small">{t("access.anybody")}</p>
          </div>
        </div>
      {:else}
        <PhoneFile {profile} {link} />
      {/if}
    </Section>
  {/each}
  <div class="actions">
    <button class="button danger" type="button" onclick={() => open("replace")}>{t("access.replace")}</button>
    <button class="button danger" type="button" onclick={() => open("delete")}>{t("delete")}</button>
  </div>
</Page>

<Dialog bind:open={() => dialog === "edit", () => (dialog = undefined)} title={profile.name}>
  <form class="form" onsubmit={save} novalidate>
    <Field label={t("access.name")}>{#snippet children(field)}<input class="input" maxlength="60" {...field} bind:value={form.name} />{/snippet}</Field>
    <Field label={t("access.lastDay")} hint={t("access.lastDayHint")}>{#snippet children(field)}<input class="input date" type="date" {...field} bind:value={form.until} />{/snippet}</Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("save")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
<Dialog bind:open={() => dialog === "replace", () => (dialog = undefined)} title={t("access.replaceTitle")}>
  <form class="form" onsubmit={replace}>
    <p>{t("access.replaceAbout")}</p>
    <Problems list={task.problems} />
    <Submit {task} text={t("access.replace")} isDanger oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
<Dialog bind:open={() => dialog === "delete", () => (dialog = undefined)} title={t("access.deleteTitle", { name: profile.name })}>
  <form class="form" onsubmit={remove}>
    <p>{t("access.deleteAbout")}</p>
    <Problems list={task.problems} />
    <Submit {task} text={t("delete")} isDanger oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>
