<!-- The sections and the page that is open. On a phone the sections are at the bottom. -->
<script lang="ts">
  import { fleet } from "../fleet.svelte.ts";
  import { kept } from "../kept.svelte.ts";
  import Group from "../access/Group.svelte";
  import ChangesBar from "../changes/ChangesBar.svelte";
  import History from "../changes/History.svelte";
  import Brand from "../parts/Brand.svelte";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import Search from "../parts/Search.svelte";
  import ThemeButton from "../parts/ThemeButton.svelte";
  import Toast from "../parts/Toast.svelte";
  import type { IconName } from "../parts/icons.ts";
  import { router } from "../router.svelte.ts";
  import FilterPage from "../routes/FilterPage.svelte";
  import RoutePage from "../routes/RoutePage.svelte";
  import Routes from "../routes/Routes.svelte";
  import SetPage from "../routes/SetPage.svelte";
  import { session } from "../session.svelte.ts";
  import { t, type Key } from "../words.svelte.ts";
  import Access from "./Access.svelte";
  import Journal from "./Journal.svelte";
  import Missing from "./Missing.svelte";
  import NewServer from "./NewServer.svelte";
  import Overview from "./Overview.svelte";
  import Phone from "./Phone.svelte";
  import Profile from "./Profile.svelte";
  import Server from "./Server.svelte";
  import Servers from "./Servers.svelte";
  import Settings from "./Settings.svelte";

  const sections: { path: string; icon: IconName; label: Key }[] = [
    { path: "", icon: "overview", label: "overview.title" },
    { path: "servers", icon: "nodes", label: "servers.title" },
    { path: "routes", icon: "route", label: "routes.title" },
    { path: "access", icon: "people", label: "access.title" },
    { path: "settings", icon: "settings", label: "settings.title" },
  ];

  let search = $state<Search>();
  const place = $derived(router.parts.join("/"));
  const [section, id, third] = $derived([router.parts[0] ?? "", router.parts[1], router.parts[2]]);
  const has = (list: { id: string }[], one: string) => list.some((x) => x.id === one);
  const current = $derived(section === "phone" ? "access" : section);

  const at = $derived(sections.findIndex((s) => s.path === current));

  void fleet.load();
  kept.begin();

  // Work on a server is followed closely. Otherwise the page looks now and then: another window, a program or
  // a new version of the panel may have changed something.
  const refresh = () => document.visibilityState === "visible" && fleet.load();
  $effect(() => {
    const timer = setInterval(refresh, fleet.isAway ? 3000 : fleet.isWorking ? 1000 : 10_000);
    return () => clearInterval(timer);
  });
</script>

<svelte:document onvisibilitychange={refresh} />

{#snippet links()}
  {#each sections as s (s.path)}
    <a class="nav-item" href="/{s.path}" aria-current={s.path === current ? "page" : undefined}><Icon name={s.icon} size={18} />{t(s.label)}</a>
  {/each}
{/snippet}

<div class="shell">
  <div class="topbar"><Brand />{#if session.now?.demo}<span class="chip">{t("demo.inside")}</span>{/if}<span class="topbar-buttons"><button class="button quiet icon-only" type="button" aria-label={t("search.title")} title="{t('search.title')} (Ctrl+K)" onclick={() => search?.open()}><Icon name="search" /></button><ThemeButton /></span></div>
  <nav class="nav" aria-label={t("sections")}>{#if at >= 0}<span class="nav-now" style:--at={at}></span>{/if}{@render links()}</nav>
  <main class="main">
    {#if fleet.isAway}<p class="strip danger" role="alert">{t("away.inside")}</p>{/if}
    {#if section === "settings"}
      {#if id === "journal"}<Journal />{:else if id === "history"}<History />{:else}<Settings />{/if}
    {:else if fleet.state?.problems.length}
      <header class="page-header"><h1 class="page-title">{t("broken.title")}</h1></header>
      <div class="page-body">
        <p>{t("broken.about")}</p>
        <Problems list={fleet.state.problems} />
        <div class="actions"><button class="button primary" type="button" onclick={() => fleet.load()}><Icon name="refresh" />{t("retry")}</button></div>
      </div>
    {:else if fleet.state}
      {#key place}
        {#if section === ""}<Overview />
        {:else if place === "servers"}<Servers />
        {:else if place === "servers/new"}<NewServer />
        {:else if section === "servers" && fleet.server(id)}<Server {id} />
        {:else if place === "routes"}<Routes />
        {:else if section === "routes" && id === "lists" && has(fleet.state.filters, third)}<FilterPage id={third} />
        {:else if section === "routes" && id === "sets" && has(fleet.state.ruleSets, third)}<SetPage id={third} />
        {:else if section === "routes" && has(fleet.state.routes, id)}<RoutePage {id} />
        {:else if place === "access"}<Access />
        {:else if section === "access" && id === "groups" && has(fleet.state.groups, third)}<Group id={third} />
        {:else if section === "access" && fleet.profile(id)}<Profile {id} />
        {:else if section === "phone" && fleet.profile(id)}<Phone {id} />
        {:else}<Missing />{/if}
      {/key}
    {/if}
    <ChangesBar />
  </main>
</div>
<Toast />
<Search bind:this={search} />
