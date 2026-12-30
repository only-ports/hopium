<!-- Changes in words, for a server or for a version of the settings. -->
<script lang="ts">
  import type { Change, Server } from "../api.ts";
  import { fleet } from "../fleet.svelte.ts";
  import { t, words } from "../words.svelte.ts";

  let { list, server, isPast = false }: { list: Change[]; server?: Server; isPast?: boolean } = $props();
  const signs = $derived({ "+": isPast ? "versions.added" : "plan.new", "-": isPast ? "versions.gone" : "plan.gone", "~": isPast ? "versions.changed" : "plan.changed" } as const);

  /** An entry that is on its way out is not among the entries any more, but its id tells the protocol. */
  const titleOf = (id: string) => fleet.protocol(server?.entries.find((e) => e.id === id)?.protocol ?? id)?.title ?? id;

  function nameOf(c: Change) {
    if (c.kind === "settings" || c.kind === "keys" || c.kind === "lists") return t(`plan.${c.kind}`);
    const title = c.kind === "entry" ? titleOf(c.name) : c.name;
    const name = c.kind === "program" ? title : `${t(`plan.${c.kind}`)} ${title}`;
    return c.port ? `${name}, ${t("entry.port", { port: c.port })}` : name;
  }
</script>

<ul class="changes">
  {#each list as change, i (i)}
    <li class="change">
      <span class={["tag", { good: change.action === "+", danger: change.action === "-" }]}>{t(signs[change.action])}</span>
      <span><b>{nameOf(change)}</b>{#each change.details as detail, n (n)}<span class="muted small">{words.problem(detail)}</span>{/each}</span>
    </li>
  {/each}
</ul>
