<!-- The way of the traffic: clients, places with their servers, the internet. -->
<script lang="ts">
  import type { Found, Route } from "../api.ts";
  import { fleet, healthOf } from "../fleet.svelte.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Icon from "../parts/Icon.svelte";
  import Mark from "../parts/Mark.svelte";
  import Menu, { type MenuItem } from "../parts/Menu.svelte";
  import Status from "../parts/Status.svelte";
  import { t } from "../words.svelte.ts";
  import { addSpare, insertAt, makeMain, makeSpare, movePlace, moveSpare, setApart, without } from "./places.ts";
  import { nameOf } from "./target.ts";

  type Props = { route: Pick<Route, "places">; /** The way of a site, it is lit. */ found?: Found; onchange: (places: string[][], removed?: string) => void };
  let { route, found, onchange }: Props = $props();
  type Spot = { gap: number } | { place: number };

  let width = $state(0);
  let spot = $state<Spot>();
  const places = $derived(route.places);
  const isWide = $derived(width === 0 || width >= 230 + places.length * 230);
  const free = $derived(fleet.servers.filter((s) => !places.flat().includes(s.id)));
  const isLit = (server: string) => !!found && !found.block && (found.from === server || found.next.some((p) => p.includes(server)));

  function pick(server: string) {
    if (!spot) return;
    onchange("gap" in spot ? insertAt(places, spot.gap, [server]) : addSpare(places, spot.place, server));
    spot = undefined;
  }

  function itemsOf(at: number, k: number): MenuItem[] {
    const server = places[at][k];
    const isMain = k === 0;
    const items: (MenuItem | false)[] = [
      !isMain && { label: t("chain.main"), icon: "check", run: () => onchange(makeMain(places, server)) },
      k > 1 && { label: t("chain.up"), icon: "up", run: () => onchange(moveSpare(places, server, -1)) },
      !isMain && k < places[at].length - 1 && { label: t("chain.down"), icon: "down", run: () => onchange(moveSpare(places, server, 1)) },
      isMain && at > 0 && { label: t("chain.sooner"), icon: "devices", run: () => onchange(movePlace(places, at, -1)) },
      isMain && at < places.length - 1 && { label: t("chain.later"), icon: "globe", run: () => onchange(movePlace(places, at, 1)) },
      !isMain && { label: t("chain.apart"), icon: "split", run: () => onchange(setApart(places, server)) },
      ...places.map((p, i) => i !== at && { label: t("chain.spareFor", { name: nameOf(p[0]) }), icon: "layers" as const, run: () => onchange(makeSpare(places, server, p[0])) }),
      places.flat().length > 1 && { label: t("chain.remove"), icon: "trash", isDanger: true, run: () => onchange(without(places, server), server) },
    ];
    return items.filter((i) => i !== false);
  }
</script>

{#snippet gap(at: number)}
  <div class="chain-gap"><button class="chain-add" type="button" aria-label={t("chain.insert")} title={t("chain.insert")} onclick={() => (spot = { gap: at })}><Icon name="plus" size={14} /></button></div>
{/snippet}

<div class={["chain", { tall: !isWide, traced: found }]} bind:clientWidth={width}>
  <div class="chain-end"><Mark icon="devices" />{t("chain.phones")}</div>
  {#each places as place, i (place[0])}
    {@render gap(i)}
    <div class="place">
      {#each place as id, k (id)}
        {const server = $derived(fleet.server(id))}
        <div class={["stop", { spare: k, lit: isLit(id) }]}>
          <div class="stop-text"><a class="stop-name" href="/servers/{id}">{server?.name ?? id}</a>
            {#if k && server && healthOf(server).level === "good"}<span class="row-note">{t("chain.isSpare")}</span>{:else if server}<Status health={healthOf(server, fleet.looking[id])} />{/if}
          </div>
          <Menu name={server?.name ?? id} items={itemsOf(i, k)} />
        </div>
      {/each}
      <button class="place-add" type="button" onclick={() => (spot = { place: i })}><Icon name="plus" size={14} />{t("chain.spare")}</button>
    </div>
  {/each}
  {@render gap(places.length)}
  <div class="chain-end"><Mark icon="globe" />{t("chain.internet")}</div>
</div>

<Dialog bind:open={() => !!spot, () => (spot = undefined)} title={spot && "place" in spot ? t("chain.spareFor", { name: nameOf(places[spot.place][0]) }) : t("chain.insert")}>
  {#if free.length}
    <ul class="rows framed">
      {#each free as server, i (server.id)}
        <li><button class="row" type="button" data-first={i === 0 || undefined} onclick={() => pick(server.id)}><span class="row-main row-title">{server.name}</span><Status health={healthOf(server, fleet.looking[server.id])} /></button></li>
      {/each}
    </ul>
  {:else}
    <div class="stack"><p>{t("chain.all")}</p><div class="actions"><a class="button secondary" href="/servers/new"><Icon name="plus" />{t("servers.add")}</a></div></div>
  {/if}
</Dialog>
