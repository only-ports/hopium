<!-- Who may connect. -->
<script lang="ts">
  import { accessOf, fleet } from "../fleet.svelte.ts";
  import { call } from "../call.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import Status from "../parts/Status.svelte";
  import Submit from "../parts/Submit.svelte";
  import { router } from "../router.svelte.ts";
  import { Task } from "../task.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";

  const task = new Task();
  const groups = $derived(fleet.state?.groups ?? []);
  const isFirst = $derived(!fleet.profiles.length);
  let isOpen = $state(false);
  let name = $state("");
  let group = $state("");
  let until = $state("");
  let isTried = $state(false);

  function open() {
    [name, group, until, isTried, task.problems] = [isFirst ? t("names.me") : "", groups[0].id, "", false, []];
    isOpen = true;
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    if (!name.trim()) return;
    const isMine = isFirst;
    const done = await task.run(() => call("POST /profiles", { body: { name: name.trim(), group, until } }));
    if (!done) return;
    await fleet.load();
    // The first one is for the owner, there is a phone to connect. Others get a link.
    router.go(`/${isMine ? "phone" : "access"}/${done.value.id}`);
  }
</script>

{#snippet give()}<button class="button primary" type="button" onclick={open}><Icon name="plus" />{t("access.give")}</button>{/snippet}

<Page title={t("access.title")} actions={isFirst ? undefined : give}>
  {#if !groups.length}<NoServers />
  {:else if isFirst}
    <div class="empty">
      <h2 class="empty-title">{t("access.none")}</h2>
      <p class="muted">{t("access.noneText")}</p>
      {@render give()}
    </div>
  {:else}
    <div class="block flush">
      <ul class="rows">
        {#each fleet.profiles as profile (profile.id)}
          <li>
            <a class="row" href="/access/{profile.id}">
              <span class="row-main"><span class="row-title">{profile.name}</span>{#if profile.until}<span class="row-note">{t("access.until", { date: words.day(profile.until) })}</span>{/if}</span>
              {#if groups.length > 1}<span class="tag">{groups.find((g) => g.id === profile.group)?.name ?? ""}</span>{/if}
              <Status health={accessOf(profile)} />
              <Icon name="right" />
            </a>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
</Page>

<Dialog bind:open={isOpen} title={t("access.give")}>
  <form class="form" onsubmit={add} novalidate>
    <Field label={t("access.name")} hint={t("access.nameHint")} error={isTried && !name.trim() ? t("access.noName") : ""}>
      {#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" data-first {...field} bind:value={name} />{/snippet}
    </Field>
    {#if groups.length > 1}
      <Field label={t("access.group")}>
        {#snippet children(field)}<select class="input select" {...field} bind:value={group}>{#each groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}</select>{/snippet}
      </Field>
    {/if}
    <Field label={t("access.lastDay")} hint={t("access.lastDayHint")}>
      {#snippet children(field)}<input class="input date" type="date" {...field} bind:value={until} />{/snippet}
    </Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("access.give")} oncancel={() => (isOpen = false)} />
  </form>
</Dialog>
