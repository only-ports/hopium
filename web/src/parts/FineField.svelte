<!-- Settings of Xray as text, for a server or for an entry. -->
<script lang="ts" module>
  import type { FineFields } from "../api.ts";
  import { call } from "../call.ts";
  let known = $state.raw<FineFields>();
  export const loadFields = async () => (known ??= await call("GET /fine-fields"));
</script>

<script lang="ts">
  import Field from "../parts/Field.svelte";
  import { t } from "../words.svelte.ts";

  let { value = $bindable(), kind }: { value: string; kind: "server" | "entry" } = $props();
  void loadFields();
  const example = $derived(kind === "server" ? "policy:\n  levels:\n    0:\n      connIdle: 600" : "streamSettings:\n  sockopt:\n    tcpKeepAliveIdle: 60");
</script>

<Field label={t("fine.label")} hint={t("fine.about")}>
  {#snippet children(field)}<textarea class="input mono lines" rows="6" autocapitalize="off" autocomplete="off" spellcheck="false" placeholder={example} {...field} bind:value></textarea>{/snippet}
</Field>
<details><summary class="link">{t("fine.fields")}</summary><ul class="fine-fields mono small">{#each known?.[kind] ?? [] as f (f)}<li>{f}</li>{/each}</ul></details>
