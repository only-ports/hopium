<!-- The sections and the page that is open. On a phone the sections are at the bottom. -->
<script lang="ts">
  import { fleet } from "../fleet.svelte.ts";
  import Brand from "../parts/Brand.svelte";
  import Icon from "../parts/Icon.svelte";
  import Problems from "../parts/Problems.svelte";
  import ThemeButton from "../parts/ThemeButton.svelte";
  import type { IconName } from "../parts/icons.ts";
  import { router } from "../router.svelte.ts";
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
    { path: "access", icon: "people", label: "access.title" },
    { path: "settings", icon: "settings", label: "settings.title" },
  ];

  const place = $derived(router.parts.join("/"));
  const [section, id] = $derived([router.parts[0] ?? "", router.parts[1]]);
  const current = $derived(section === "phone" ? "access" : section);

  void fleet.load();

  // Work on a server is followed closely. Otherwise the page is made fresh when somebody comes back to it.
  $effect(() => {
    if (!fleet.isWorking && !fleet.isAway) return;
    const timer = setInterval(() => fleet.load(), fleet.isAway ? 3000 : 1000);
    return () => clearInterval(timer);
  });
  const comeBack = () => document.visibilityState === "visible" && fleet.load();
</script>

<svelte:document onvisibilitychange={comeBack} />

{#snippet links()}
  {#each sections as s (s.path)}
    <a class="nav-item" href="/{s.path}" aria-current={s.path === current ? "page" : undefined}><Icon name={s.icon} size={18} />{t(s.label)}</a>
  {/each}
{/snippet}

<div class="shell">
  <div class="topbar"><Brand /><ThemeButton /></div>
  <nav class="nav" aria-label={t("sections")}>{@render links()}</nav>
  <main class="main">
    {#if session.now?.demo}<p class="strip">{t("demo.inside")}</p>{/if}
    {#if fleet.isAway}<p class="strip danger" role="alert">{t("away.inside")}</p>{/if}
    {#if section === "settings"}
      {#if id === "journal"}<Journal />{:else}<Settings />{/if}
    {:else if fleet.state?.problems.length}
      <div class="page-body">
        <h1 class="page-title">{t("broken.title")}</h1>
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
        {:else if place === "access"}<Access />
        {:else if section === "access" && fleet.profile(id)}<Profile {id} />
        {:else if section === "phone" && fleet.profile(id)}<Phone {id} />
        {:else}<Missing />{/if}
      {/key}
    {/if}
  </main>
</div>
