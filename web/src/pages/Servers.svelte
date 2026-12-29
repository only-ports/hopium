<script lang="ts">
  import { fleet } from "../fleet.svelte.ts";
  import Icon from "../parts/Icon.svelte";
  import Page from "../parts/Page.svelte";
  import { t } from "../words.svelte.ts";
  import NoServers from "./NoServers.svelte";
  import ServerRows from "./ServerRows.svelte";
</script>

{#snippet add()}<a class="button primary" href="/servers/new"><Icon name="plus" />{t("servers.add")}</a>{/snippet}

<Page title={t("servers.title")} actions={fleet.servers.length ? add : undefined}>
  {#if fleet.servers.length}<div class="block flush"><ServerRows /></div>{:else}<NoServers />{/if}
</Page>
