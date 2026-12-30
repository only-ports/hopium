<!-- How a person connects: the one address that renews itself, then every protocol. Codes and links are secrets, so they
     are shown and copied only when somebody asks for them. -->
<script lang="ts">
  import type { Link, PhoneFile, Profile, QR } from "../api.ts";
  import { call } from "../call.ts";
  import { fleet } from "../fleet.svelte.ts";
  import { unfold } from "../motion.ts";
  import CopyButton from "../parts/CopyButton.svelte";
  import Icon from "../parts/Icon.svelte";
  import Info from "../parts/Info.svelte";
  import Mark from "../parts/Mark.svelte";
  import Problems from "../parts/Problems.svelte";
  import QrDialog from "../parts/QrDialog.svelte";
  import Section from "../parts/Section.svelte";
  import { Task } from "../task.svelte.ts";
  import { t } from "../words.svelte.ts";

  let { profile, links }: { profile: Profile; links: Link[] } = $props();
  const task = new Task();
  type Shown = { title: string; code?: QR | null; apps: string[]; note?: string; file?: PhoneFile; text?: string };
  let shown = $state.raw<Shown>();
  let isOpen = $state(false);

  const appsOf = (l: Link) => fleet.protocol(l.protocol)?.apps ?? [];
  const titleOf = (l: Link) => fleet.protocol(l.protocol)?.title ?? l.protocol;
  const phonesOf = (l: Link) => Array.from({ length: l.text ? 0 : (fleet.protocol(l.protocol)?.phones ?? 0) }, (_, i) => i + 1);
  /** The links of a route stand together. Their server is named only where phones have a choice. */
  const routes = $derived([...new Set(links.map((l) => l.route))].map((route) => ({ route, links: links.filter((l) => l.route === route) })));
  const hasServers = $derived(new Set(links.map((l) => l.server)).size > 1);

  /** With a subscription link nobody needs the rest often, and of several routes the first is enough to begin with. */
  let folded = $state<Record<number, boolean>>({});
  const canFold = $derived(routes.length > 1 || !!profile.page);
  const isFolded = (i: number) => canFold && (folded[i] ?? (!!profile.page || i > 0));

  function show(next: Shown) {
    [shown, isOpen] = [next, true];
  }

  async function showPage() {
    const done = await task.run(() => call("GET /profiles/{id}/page", { id: profile.id }));
    if (done) show({ title: t("page.title"), code: done.value, apps: [], note: t("page.scan"), text: profile.page });
  }

  async function give(link: Link, phone: number) {
    const done = await task.run(() => call("POST /profiles/{id}/phones", { id: profile.id, body: { file: link.file, phone } }));
    if (!done) return;
    show({ title: `${titleOf(link)}, ${t("file.phone", { number: phone })}`, code: done.value.qr, apps: appsOf(link), file: done.value });
    await fleet.load();
  }

  function download(file: PhoneFile) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([file.text], { type: "text/plain" }));
    a.download = file.name;
    a.click();
    URL.revokeObjectURL(a.href);
  }
</script>

<Section title={t("access.connect")} icon="devices" info={t("access.anybody")} isFlush>
  <Problems list={task.problems} />
  {#if profile.page}
    <div class="row star">
      <Mark icon="link" tone="main" />
      <span class="row-main"><span class="row-title">{t("page.title")} <Info text={t("page.about")} /></span><span class="row-note">{t("page.apps")}</span></span>
      <span class="actions"><CopyButton value={profile.page} label={t("page.title")} isMain /><button class="button secondary" type="button" disabled={task.busy} onclick={showPage}><Icon name="qr" />QR</button></span>
    </div>
  {/if}
  {#each routes as one, i (one.route)}
    {const isShut = $derived(isFolded(i))}
    {#if canFold}<button class="rows-head" type="button" aria-expanded={!isShut} onclick={() => (folded[i] = !isShut)}><Icon name="chevron" /><Icon name="route" size={14} />{one.route}<span class="count">{one.links.length}</span></button>{/if}
    {#if !isShut}<ul class="rows" transition:unfold>
      {#each one.links as link (link.title)}
        <li class="row">
          <Mark protocol={link.protocol} />
          <span class="row-main">
            <span class="row-title">{titleOf(link)}</span>
            <span class="chips">{#if hasServers}<span class="chip"><Icon name="nodes" size={12} />{link.server}</span>{/if}<span class="row-note">{appsOf(link).join(", ")}</span></span>
          </span>
          {#if link.text}
            <span class="actions"><CopyButton value={link.text} label={link.title} text={t("access.link")} /><button class="button secondary" type="button" aria-label="QR: {link.title}" onclick={() => show({ title: titleOf(link), code: link.qr, apps: appsOf(link), text: link.text })}><Icon name="qr" />QR</button></span>
          {:else}
            <span class="slots" role="group" aria-label={t("file.phones")}>
              {#each phonesOf(link) as n (n)}<button class="button secondary" type="button" disabled={task.busy} title={t(profile.phonesGiven.includes(n) ? "file.given" : "file.free")} aria-label="{t('file.phone', { number: n })}: {t(profile.phonesGiven.includes(n) ? 'file.given' : 'file.free')}" onclick={() => give(link, n)}><Icon name={profile.phonesGiven.includes(n) ? "check" : "devices"} />{n}</button>{/each}
            </span>
            <Info text={t("file.about")} />
          {/if}
        </li>
      {/each}
    </ul>{/if}
  {/each}
</Section>

<QrDialog bind:open={isOpen} title={shown?.title ?? ""} code={shown?.code} apps={shown?.apps} note={shown?.note}>
  {#if shown?.file}<button class="button secondary" type="button" onclick={() => download(shown!.file!)}><Icon name="download" />{t("file.download")}</button>{/if}
  {#if shown?.text}<CopyButton value={shown.text} label={shown.title} text={t("access.link")} />{/if}
</QrDialog>
