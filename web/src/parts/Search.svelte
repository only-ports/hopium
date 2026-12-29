<!-- Everything by its name. Opens with a button, with Ctrl+K and with "/". -->
<script lang="ts">
  import { fleet } from "../fleet.svelte.ts";
  import { router } from "../router.svelte.ts";
  import { t, type Key } from "../words.svelte.ts";
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons.ts";

  type Item = { title: string; about: string; path: string; icon: IconName; more?: string };
  let dialog: HTMLDialogElement;
  let text = $state("");
  let at = $state(0);
  const id = $props.id();

  const pages: [Key, string, IconName][] = [["overview.title", "/", "overview"], ["servers.title", "/servers", "nodes"], ["servers.add", "/servers/new", "plus"], ["routes.title", "/routes", "route"], ["access.title", "/access", "people"], ["settings.title", "/settings", "settings"], ["backups.title", "/settings", "settings"], ["notices.title", "/settings", "settings"], ["keys.title", "/settings", "settings"], ["versions.title", "/settings/history", "undo"], ["journal.title", "/settings/journal", "settings"]];

  const items = $derived.by((): Item[] => {
    const s = fleet.state;
    if (!s) return [];
    return [
      ...s.servers.flatMap((x) => [
        { title: x.name, about: x.address, path: `/servers/${x.id}`, icon: "nodes" as const },
        ...x.entries.map((e) => ({ title: fleet.protocol(e.protocol)?.title ?? e.protocol, about: `${x.name}, ${t("entry.port", { port: e.port })}`, path: `/servers/${x.id}`, icon: "nodes" as const })),
        ...x.exits.map((e) => ({ title: e.name, about: `${t("exits.title")}, ${x.name}`, path: `/servers/${x.id}`, icon: "exit" as const })),
      ]),
      ...s.routes.map((x) => ({ title: x.name, about: t("routes.title"), path: `/routes/${x.id}`, icon: "route" as const })),
      ...s.filters.map((x) => ({ title: x.name, about: t("filters.title"), path: `/routes/lists/${x.id}`, icon: "globe" as const, more: x.lines.join(" ") })),
      ...s.ruleSets.map((x) => ({ title: x.name, about: t("sets.title"), path: `/routes/sets/${x.id}`, icon: "layers" as const })),
      ...s.groups.map((x) => ({ title: x.name, about: t("groups.title"), path: `/access/groups/${x.id}`, icon: "people" as const })),
      ...s.profiles.map((x) => ({ title: x.name, about: t("access.title"), path: `/access/${x.id}`, icon: "phone" as const })),
      ...pages.map(([key, path, icon]) => ({ title: t(key), about: "", path, icon })),
    ];
  });
  const plain = (s: string) => s.toLowerCase().replaceAll("ё", "е");
  const found = $derived.by(() => {
    const words = plain(text).split(/\s+/).filter(Boolean);
    if (!words.length) return items.slice(-pages.length);
    const rank = (i: Item) => {
      const [title, all] = [plain(i.title), plain(`${i.title} ${i.about} ${i.more ?? ""}`)];
      if (!words.every((w) => all.includes(w))) return -1;
      return title.startsWith(words[0]) ? 2 : title.includes(words[0]) ? 1 : 0;
    };
    return items.map((i) => ({ i, r: rank(i) })).filter((x) => x.r >= 0).sort((a, b) => b.r - a.r).slice(0, 12).map((x) => x.i);
  });

  export function open() {
    [text, at] = ["", 0];
    dialog.showModal();
  }

  function go(item?: Item) {
    if (!item) return;
    dialog.close();
    router.go(item.path);
  }

  function press(e: KeyboardEvent) {
    if (e.key === "ArrowDown") at = Math.min(at + 1, found.length - 1);
    else if (e.key === "ArrowUp") at = Math.max(at - 1, 0);
    else if (e.key === "Enter") go(found[at]);
    else return;
    e.preventDefault();
  }

  function shortcut(e: KeyboardEvent) {
    const isTyping = (e.target as Element).closest?.("input, textarea, select, dialog");
    if ((e.code === "KeyK" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !isTyping)) {
      if (document.querySelector("dialog[open]")) return;
      e.preventDefault();
      open();
    }
  }
</script>

<svelte:document onkeydown={shortcut} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog class="dialog search" bind:this={dialog} aria-label={t("search.title")} onclick={(e) => e.target === dialog && dialog.close()}>
  <input class="search-input" type="search" role="combobox" aria-expanded="true" aria-controls="{id}-list" aria-activedescendant="{id}-{at}" aria-label={t("search.title")} placeholder={t("search.hint")} autocomplete="off" autocapitalize="off" spellcheck="false" bind:value={text} oninput={() => (at = 0)} onkeydown={press} />
  <ul class="search-list" id="{id}-list" role="listbox">
    {#each found as item, i (i)}
      <li id="{id}-{i}" class={["search-item", { now: i === at }]} role="option" aria-selected={i === at} onclick={() => go(item)} onpointermove={() => (at = i)}><Icon name={item.icon} /><span class="search-title">{item.title}</span><span class="muted small">{item.about}</span></li>
    {:else}<li class="search-item muted">{t("search.none")}</li>{/each}
  </ul>
</dialog>
