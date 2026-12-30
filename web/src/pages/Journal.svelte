<!-- What was done in the panel. It keeps codes and values, so it is shown in the language of today. -->
<script lang="ts">
  import type { Event } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import type { IconName } from "../parts/icons.ts";
  import Mark from "../parts/Mark.svelte";
  import Page from "../parts/Page.svelte";
  import Problems from "../parts/Problems.svelte";
  import { Task } from "../task.svelte.ts";
  import { sayAmount } from "../units.ts";
  import { t, words, type Key } from "../words.svelte.ts";

  const PAGE = 50;
  const task = new Task();
  let list = $state.raw<Event[]>([]);
  let isAll = $state(false);

  async function more() {
    const query = list.length ? { before: String(list.at(-1)!.id) } : undefined;
    const done = await task.run(() => call("GET /journal", { query }));
    if (!done) return;
    list = [...list, ...done.value];
    isAll = done.value.length < PAGE;
  }
  void more();

  function valuesOf({ values }: Event) {
    const said = { ...values };
    if (said.protocol) said.protocol = fleet.protocol(said.protocol)?.title ?? said.protocol;
    if (said.limit) said.limit = sayAmount(said.limit);
    if (/^\d{4}-\d\d-\d\d$/.test(said.date ?? "")) said.date = words.day(said.date);
    return said;
  }

  const kinds: Record<string, IconName> = { server: "nodes", entry: "door", exit: "exit", profile: "user", phone: "devices", access: "calendar", traffic: "chart", route: "route", filter: "list", list: "list", rules: "layers", group: "people", went: "undo", backup: "archive", restored: "archive", notice: "bell", notices: "bell", test: "bell", key: "key" };
  const bad = ["server-failed", "server-down", "entry-blocked", "access-ended", "traffic-spent", "traffic-most", "notice-lost", "login-paused"];
  const iconOf = (e: Event) => kinds[e.code.split("-")[0]] ?? "lock";
</script>

<Page title={t("journal.title")} back={{ label: t("settings.title"), href: "/settings" }} isNarrow>
  <Problems list={task.problems} />
  <div class="block flush">
    <ul class="rows">
      {#each list as event (event.id)}<li class="row"><Mark icon={iconOf(event)} tone={bad.includes(event.code) ? "warn" : ""} /><span class="row-main">{t(`journal.events.${event.code}` as Key, valuesOf(event))}</span><time class="row-note">{words.moment(event.at)}</time></li>{/each}
    </ul>
  </div>
  {#if !isAll && list.length}<div class="actions"><button class="button secondary" type="button" disabled={task.busy} onclick={more}>{t("journal.more")}</button></div>{/if}
</Page>
