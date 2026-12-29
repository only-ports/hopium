<!-- Dark on white in both themes, otherwise cameras do not read it. -->
<script lang="ts">
  import type { QR } from "../api.ts";

  let { code, label, isSmall = false }: { code: QR; label: string; isSmall?: boolean } = $props();
  const size = $derived(code.size + 8);
</script>

<svg class={["qr", isSmall && "small"]} viewBox="-4 -4 {size} {size}" role="img" aria-label={label}><path d={code.path} /></svg>
