<!-- Every version of the settings and the way back to it. -->
<script lang="ts">
  import type { Version } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Confirm from "../parts/Confirm.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import { Task } from "../task.svelte.ts";
  import { toasts } from "../toasts.svelte.ts";
  import { t, words } from "../words.svelte.ts";
  import ChangeList from "./ChangeList.svelte";

  const loading = new Task();
  const task = new Task();
  let list = $state.raw<Version[]>([]);
  let chosen = $state.raw<Version>();

  async function load() {
    const done = await loading.run(() => call("GET /versions"));
    if (done) list = done.value;
  }
  void load();

  async function back() {
    await call("POST /versions/back", { body: { id: chosen!.id } });
    await fleet.load();
    await load();
    toasts.show(t("changes.restored"));
  }
</script>

<Page title={t("versions.title")} back={{ label: t("settings.title"), href: "/settings" }} isNarrow>
  <Problems list={loading.problems} />
  <ul class="versions">
    {#each list as v, i (v.id)}
      <li class="block">
        <header class="block-header"><time class="block-title">{words.moment(v.at)}</time>{#if i}<button class="button quiet" type="button" onclick={() => (chosen = v)}>{t("versions.back")}</button>{:else}<span class="muted small">{t("versions.now")}</span>{/if}</header>
        {#if v.changes.length}<div class="block-body tight"><ChangeList list={v.changes} isPast /></div>{/if}
      </li>
    {:else}{#if !loading.busy}<li class="muted">{t("versions.none")}</li>{/if}{/each}
  </ul>
</Page>

<Confirm bind:open={() => !!chosen, () => (chosen = undefined)} title={t("versions.backTitle", { time: chosen ? words.moment(chosen.at) : "" })} text={t("versions.backAbout")} button={t("versions.back")} {task} run={back} />
