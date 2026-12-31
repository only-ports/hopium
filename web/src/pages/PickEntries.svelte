<!-- The entries for a new server. The ports are free ones, so they are rarely changed. -->
<script lang="ts" module>
  export type Choice = { protocol: string; title: string; network: string; isOn: boolean; port: string; site?: string };
</script>

<script lang="ts">
  import Callout from "../parts/Callout.svelte";
  import { clash, siteAt } from "../fleet.svelte.ts";
  import { unfold } from "../motion.ts";
  import Field from "../parts/Field.svelte";
  import Mark from "../parts/Mark.svelte";
  import { t, words } from "../words.svelte.ts";

  let { list = $bindable(), isTried }: { list: Choice[]; isTried: boolean } = $props();
  const uid = $props.id();
  const count = $derived(list.filter((c) => c.isOn).length);

  export function errorOf(choice: Choice): string {
    const port = Number(choice.port);
    if (!(port >= 1 && port <= 65535)) return t("entry.badPort");
    return clashesOf(choice).includes("port") ? t("entry.samePort") : "";
  }

  const siteOf = (c: Choice) => siteAt(c.protocol, c.site === undefined ? {} : { site: c.site });
  const clashesOf = (choice: Choice) => list.filter((c) => c !== choice && c.isOn && Number(c.port) === Number(choice.port)).map((c) => clash(choice.protocol, c.protocol, siteOf(choice), siteOf(c)));

  export const siteErrorOf = (choice: Choice): string => (clashesOf(choice).includes("site") ? t("entry.otherSite") : "");
</script>

<ul class="picks">
  {#each list as choice (choice.protocol)}
    {const id = $derived(`${uid}-${choice.protocol}`)}
    {const error = $derived(choice.isOn ? errorOf(choice) : "")}
    <li class="pick">
      <input class="check" type="checkbox" {id} aria-describedby="{id}-note" bind:checked={choice.isOn} />
      <Mark protocol={choice.protocol} />
      <div class="pick-text"><label class="pick-title" for={id}>{choice.title}</label><p class="muted small" id="{id}-note">{words.maybe(`protocols.${choice.protocol}`)}</p>
        {#if choice.isOn}
          <div transition:unfold><div class="pick-fields">
            <Field label={t("entry.portOf", { network: choice.network.toUpperCase() })} {error}>
              {#snippet children(field)}<input class="input port mono" inputmode="numeric" maxlength="5" {...field} bind:value={choice.port} />{/snippet}
            </Field>
            {#if choice.site !== undefined}
              <Field label={words.maybe("fields.site.label")} info={words.maybe("fields.site.info")} error={isTried && !choice.site.trim() ? t("entry.noSite") : siteErrorOf(choice)}>
                {#snippet children(field)}<input class="input mono" autocapitalize="off" autocomplete="off" spellcheck="false" placeholder="www.example.com" {...field} bind:value={choice.site} />{/snippet}
              </Field>
            {/if}
          </div></div>
        {/if}
      </div>
    </li>
  {/each}
</ul>
{#if count === 1}<Callout level="warning">{t("new.oneEntry")}</Callout>
{:else if !count}<Callout level={isTried ? "danger" : "warning"}>{t("new.noEntry")}</Callout>{/if}
