<!-- A code for a camera, big and only when somebody has asked for it: whoever sees it can connect. -->
<script lang="ts">
  import type { Snippet } from "svelte";
  import type { QR } from "../api.ts";
  import { t } from "../words.svelte.ts";
  import Dialog from "./Dialog.svelte";
  import Qr from "./Qr.svelte";

  type Props = { open: boolean; title: string; code?: QR | null; apps?: string[]; note?: string; children?: Snippet };
  let { open = $bindable(), title, code, apps = [], note, children }: Props = $props();
</script>

<Dialog bind:open {title}>
  <div class="qr-dialog">
    {#if code}<Qr {code} label={t("access.qr")} />{/if}
    {#if apps.length}<div class="chips"><span class="muted small">{t("access.scan")}</span>{#each apps as a (a)}<span class="chip">{a}</span>{/each}</div>{/if}
    {#if note}<p class="muted small">{note}</p>{/if}
    {#if children}<div class="actions">{@render children()}</div>{/if}
  </div>
</Dialog>
