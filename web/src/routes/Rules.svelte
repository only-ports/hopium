<!-- What goes where, of a route or of a set. The first rule that fits counts, so the order matters. -->
<script lang="ts">
  import type { Found, Route, Rule, Target } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import Dialog from "../parts/Dialog.svelte";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import Menu, { type MenuItem } from "../parts/Menu.svelte";
  import Problems from "../parts/Problems.svelte";
  import Section from "../parts/Section.svelte";
  import Submit from "../parts/Submit.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";
  import FilterFields from "./FilterFields.svelte";
  import { choicesOf, coveredBy, filterOf, LAST, setOf, valueOf } from "./target.ts";

  type Props = { rules: Rule[]; /** Without a route these are the rules of a set. */ route?: Route; found?: Found; onchange: (rules: Rule[]) => void; onrest?: (rest: Target) => void };
  let { rules, route, found, onchange, onrest }: Props = $props();

  const NEW = "+";
  const task = new Task();
  const choices = $derived(choicesOf(route));
  const covered = $derived(coveredBy(rules));
  const filters = $derived(fleet.state?.filters ?? []);
  const sets = $derived((fleet.state?.ruleSets ?? []).filter((s) => !rules.some((r) => r.set === s.id)));
  let dialog = $state<"rule" | "set">();
  let form = $state({ filter: "", name: "", lines: "", where: "last", set: "" });
  let isTried = $state(false);

  const targetOf = (value: string) => choices.find((c) => c.value === value)?.target ?? LAST;
  const linesOf = (text: string) => text.split("\n").map((l) => l.trim()).filter(Boolean);
  const isHit = (r: Rule) => !!found?.filter && (r.set ? r.set === found.set : !found.set && r.filter === found.filter);

  function open(which: "rule" | "set") {
    [isTried, task.problems] = [false, []];
    form = { filter: filters.find((f) => !rules.some((r) => r.filter === f.id))?.id ?? NEW, name: "", lines: "", where: choices[1]?.value ?? "last", set: sets[0]?.id ?? "" };
    dialog = which;
  }

  function change(at: number, value: string) {
    onchange(rules.map((r, i) => (i === at ? { ...r, target: targetOf(value) } : r)));
  }

  function move(at: number, by: number) {
    const next = [...rules];
    [next[at], next[at + by]] = [next[at + by], next[at]];
    onchange(next);
  }

  function itemsOf(at: number): MenuItem[] {
    const items: (MenuItem | false)[] = [
      at > 0 && { label: t("chain.up"), icon: "up", run: () => move(at, -1) },
      at < rules.length - 1 && { label: t("chain.down"), icon: "down", run: () => move(at, 1) },
      { label: t("delete"), icon: "trash", isDanger: true, run: () => onchange(rules.filter((_, i) => i !== at)) },
    ];
    return items.filter((i) => i !== false);
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    isTried = true;
    const target = targetOf(form.where);
    if (dialog === "set") {
      if (form.set) onchange([...rules, { set: form.set, filter: "", target: { block: false, leave: "", exit: "" } }]);
      dialog = undefined;
      return;
    }
    let { filter } = form;
    if (filter === NEW) {
      const lines = linesOf(form.lines);
      if (!form.name.trim() || !lines.length) return;
      const done = await task.run(() => call("POST /filters", { body: { name: form.name, lines } }));
      if (!done) return;
      filter = done.value.id;
      await fleet.load();
    }
    dialog = undefined;
    onchange([...rules, { set: "", filter, target }]);
  }
</script>

{#snippet actions()}
  <button class="button quiet" type="button" onclick={() => open("rule")}><Icon name="plus" />{t("rules.add")}</button>
  {#if route}<button class="button quiet" type="button" onclick={() => open("set")}><Icon name="plus" />{t("rules.addSet")}</button>{/if}
{/snippet}
{#snippet where(value: Target, label: string, onpick: (value: string) => void)}
  <select class="input select" aria-label={label} value={valueOf(value)} onchange={(e) => onpick(e.currentTarget.value)}>
    {#each choices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
  </select>
{/snippet}

<Section title={t("rules.title")} isFlush {actions}>
  <ul class="rows">
    {#each rules as rule, i (rule.set || rule.filter + i)}
      {const list = $derived(rule.set ? undefined : filterOf(rule.filter))}
      {const set = $derived(rule.set ? setOf(rule.set) : undefined)}
      <li class={["row rule", { lit: isHit(rule) }]}>
        <span class="row-main">
          <a class="row-title" href={rule.set ? `/routes/sets/${rule.set}` : `/routes/lists/${rule.filter}`}>{set?.name ?? list?.name}</a>
          {#if set}<span class="row-note">{t("rules.set")}, {t("rules.count", { count: set.rules.length })}</span>
          {:else if covered[i]}<span class="row-note warning"><Icon name="warning" size={14} />{t("rules.covered")}</span>
          {:else if list}<span class="row-note">{list.lines.slice(0, 3).join(", ")}{list.lines.length > 3 ? "…" : ""}</span>{/if}
        </span>
        <span class="rule-where">{#if !rule.set}{@render where(rule.target, `${t("rules.where")}: ${list?.name}`, (v) => change(i, v))}{/if}</span>
        <Menu label={t("more", { name: set?.name ?? list?.name ?? "" })} items={itemsOf(i)} />
      </li>
    {/each}
    {#if route && onrest}
      <li class={["row rule", { lit: found && !found.filter }]}>
        <span class="row-main row-title">{rules.length ? t("rules.rest") : t("rules.all")}</span>
        <span class="rule-where">{@render where(route.rest, t("rules.rest"), (v) => onrest(targetOf(v)))}</span>
        <span class="menu-room"></span>
      </li>
    {:else if !rules.length}
      <li class="row muted">{t("rules.empty")}</li>
    {/if}
  </ul>
</Section>
{#if rules.length > 1}<p class="muted small">{t("rules.about")}</p>{/if}

<Dialog bind:open={() => dialog === "rule", () => (dialog = undefined)} title={t("rules.add")}>
  <form class="form" onsubmit={add} novalidate>
    <Field label={t("rules.filter")}>
      {#snippet children(field)}<select class="input select" {...field} bind:value={form.filter}>{#each filters as f (f.id)}<option value={f.id}>{f.name}</option>{/each}<option value={NEW}>{t("rules.newFilter")}</option></select>{/snippet}
    </Field>
    {#if form.filter === NEW}<FilterFields bind:name={form.name} bind:lines={form.lines} {isTried} />{/if}
    <Field label={t("rules.where")}>
      {#snippet children(field)}<select class="input select" {...field} bind:value={form.where}>{#each choices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}</select>{/snippet}
    </Field>
    <Problems list={task.problems} />
    <Submit {task} text={t("add")} oncancel={() => (dialog = undefined)} />
  </form>
</Dialog>

<Dialog bind:open={() => dialog === "set", () => (dialog = undefined)} title={t("rules.addSet")}>
  {#if sets.length}
    <form class="form" onsubmit={add} novalidate>
      <Field label={t("rules.set")}>{#snippet children(field)}<select class="input select" {...field} bind:value={form.set}>{#each sets as s (s.id)}<option value={s.id}>{s.name}</option>{/each}</select>{/snippet}</Field>
      <Submit {task} text={t("add")} oncancel={() => (dialog = undefined)} />
    </form>
  {:else}<p>{t("rules.noSets")}</p>{/if}
</Dialog>
