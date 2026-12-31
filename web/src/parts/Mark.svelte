<!-- A small picture of what a line is about. Protocols have colors of their own, everything else is gray. -->
<script lang="ts" module>
  import type { IconName } from "./icons.ts";
  const icons: Record<string, IconName> = { placebo: "pill", vless: "zap", "vless-xhttp": "waypoints", amneziawg: "amneziawg" };
</script>

<script lang="ts">
  import Icon from "./Icon.svelte";

  type Props = { /** A protocol, or a name of an icon. */ protocol?: string; icon?: IconName; tone?: "main" | "block-it" | "warn" | ""; isSmall?: boolean; title?: string };
  let { protocol = "", icon, tone = "", isSmall = false, title }: Props = $props();
</script>

<span class={["mark", protocol, tone, { small: isSmall }]} {title}><Icon name={icon ?? icons[protocol] ?? "zap"} size={isSmall ? 14 : 18} />{#if title}<span class="sr">{title}</span>{/if}</span>
