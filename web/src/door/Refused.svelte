<!-- Instead of a login at an address that the panel does not know: by the IP of a server, or by a foreign name that leads here. -->
<script lang="ts">
  import CopyLine from "../parts/CopyLine.svelte";
  import { t } from "../words.svelte.ts";
  import Door from "./Door.svelte";

  const port = location.port || "80";
  const host = location.hostname.includes(":") ? location.hostname.slice(1, -1) : location.hostname;
  const tunnel = `ssh -N -o ExitOnForwardFailure=yes -L ${port}:127.0.0.1:${port} root@${host}`;
  const local = `http://localhost:${port}`;
</script>

<Door title={t("refused.title")} about={t("refused.about", { address: location.host })}>
  <div class="stack">
    <p>{t("refused.first")}</p>
    <CopyLine value={tunnel} label={t("command")} isTall isMain />
  </div>
  <p>{t("refused.then")} <a class="link mono" href={local}>{local}</a></p>
</Door>
