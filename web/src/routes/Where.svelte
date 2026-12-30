<!-- A site is typed, the answer tells which rule catches it. The chain and the rules show the same. -->
<script lang="ts">
  import type { Found, Route } from "../api.ts";
  import { call } from "../call.ts";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import { exitOf, filterOf, nameOf, setOf } from "./target.ts";

  let { route, found = $bindable() }: { route: Route; found?: Found } = $props();
  const id = $props.id();
  const task = new Task();
  let site = $state("");

  // Asked again when the route changes, a moment after the last letter.
  $effect(() => {
    const text = site.trim();
    void route;
    if (!text.includes(".")) {
      found = undefined;
      return;
    }
    const timer = setTimeout(async () => {
      const done = await task.run(() => call("GET /routes/{id}/where", { id: route.id, query: { site: text } }));
      if (site.trim() === text) found = done?.value;
    }, 350);
    return () => clearTimeout(timer);
  });

  const why = $derived.by(() => {
    if (!found?.filter) return t("where.rest");
    const name = filterOf(found.filter)?.name ?? "";
    return found.set ? t("where.set", { name, set: setOf(found.set)?.name ?? "" }) : t("where.rule", { name });
  });
  const end = $derived.by(() => {
    if (!found) return "";
    if (found.block) return t("where.block");
    const at = (found.next.at(-1) ?? [found.from]).map(nameOf).join(" / ");
    return found.exit ? t("where.exit", { exit: exitOf(found.exit)?.exit.name ?? "", name: at }) : t("where.out", { name: at });
  });
</script>

<div class="block where">
  <label class="label-line" for={id}><Icon name="search" /><span class="field-label">{t("where.label")}</span></label>
  <input class="input mono" {id} inputmode="url" autocapitalize="off" autocomplete="off" spellcheck="false" placeholder="youtube.com" bind:value={site} />
  <p aria-live="polite">{#if found}<span class="chips"><span class="chip">{why}</span><Icon name="right" size={14} /><b>{end}</b></span>{:else if !task.problems.length}<span class="muted">{t("where.hint")}</span>{/if}</p>
  {#if site.trim()}<Problems list={task.problems} level="warning" />{/if}
</div>
