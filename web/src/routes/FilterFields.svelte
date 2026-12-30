<!-- The name and the lines of a list of sites, with the ready lists of Xray at hand. -->
<script lang="ts">
  import { call } from "../call.ts";
  import Field from "../parts/Field.svelte";
  import Icon from "../parts/Icon.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { name = $bindable(), lines = $bindable(), isTried = false }: { name: string; lines: string; isTried?: boolean } = $props();
  const id = $props.id();
  const loading = new Task();
  let ready = $state.raw<string[]>([]);
  let one = $state("");
  const usual = ["geosite:youtube", "geosite:netflix", "geosite:telegram", "geosite:openai", "geosite:instagram", "geosite:category-ads-all"];

  async function load() {
    if (ready.length || loading.busy) return;
    const done = await loading.run(() => call("GET /ready-lists"));
    if (done) ready = done.value;
  }

  function take(line: string) {
    const text = line.trim();
    if (!text) return;
    if (!lines.split("\n").includes(text)) lines = (lines.trim() ? lines.trimEnd() + "\n" : "") + text;
    if (!name.trim() && text.includes(":")) name = text.split(":")[1].replace(/^./, (c) => c.toUpperCase());
    one = "";
  }
</script>

<Field label={t("name")} error={isTried && !name.trim() ? t("noName") : ""}>{#snippet children(field)}<input class="input" maxlength="60" autocomplete="off" {...field} bind:value={name} />{/snippet}</Field>
<Field label={t("filters.lines")} info={t("filters.linesHint")} error={isTried && !lines.trim() ? t("rules.noFilter") : ""}>
  {#snippet children(field)}<textarea class="input mono lines" rows="6" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} bind:value={lines}></textarea>{/snippet}
</Field>
<Field label={t("filters.ready")} info={t("filters.readyHint")}>
  {#snippet children(field)}
    <div class="with-button">
      <input class="input mono" list="{id}-ready" placeholder="geosite:youtube" autocapitalize="off" autocomplete="off" spellcheck="false" {...field} onfocus={load} bind:value={one} onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); take(one); } }} />
      <button class="button secondary" type="button" disabled={!one.trim()} onclick={() => take(one)}>{#if loading.busy}<Icon name="loader" />{/if}{t("add")}</button>
    </div>
    <datalist id="{id}-ready">{#each ready.length ? ready : usual as r (r)}<option value={r}></option>{/each}</datalist>
  {/snippet}
</Field>
