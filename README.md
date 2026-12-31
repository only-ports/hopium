<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
    <img src="docs/images/logo-light.svg" alt="Hopium" height="60">
  </picture>
</p>

<p align="center">
  Self-hosted panel that runs your own proxy servers as one fleet:<br>
  routes, access and updates, no agent on the servers.
</p>

<p align="center">
  <a href="#start">Start</a> &middot;
  <a href="docs/panel.md">The panel</a> &middot;
  <a href="docs/routes.md">Routes</a> &middot;
  <a href="docs/api.md">API</a> &middot;
  <a href="docs/modules.md">Your own protocol</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
  <img src="docs/images/overview-light.png" alt="The overview: traffic of the last 30 days, who used it, and how it goes from clients through Warsaw, Paris and Oslo to the internet">
</picture>

<br>

> [!NOTE]
> This is an early version. Until 1.0 the format of `hopium.yaml` and of modules, the API and the names for themes may still
> change.

## What it does

- **Sets up servers over SSH.** It installs Xray and a small gate of its own. The panel stays on your computer or on one server
  of yours.
- **Shows a plan first.** You see what will change and who loses the connection for a second. If a service does not start, the
  server goes back to what it was.
- **Gives and takes access without a restart.** Nobody else loses a connection. Groups share routes, limits of traffic and end
  dates.
- **Leads traffic through several servers.** A [route](docs/routes.md) has spare servers and rules: block these sites, let those
  out at the first server.
- **Notices a block.** Every 10 minutes it comes in through every entry like a client does. When a server goes silent or access
  ends, a message comes to Telegram or a webhook.
- **Puts several protocols on port 443.** Some networks let only the usual ports through, so Placebo and VLESS can share one.
- **Keeps everything in one file.** `hopium.yaml` has no secrets and can live in git. The browser and the terminal work with the
  same one.

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/route-dark.png">
        <img src="docs/images/route-light.png" alt="A route: clients, then Warsaw, then Paris with Oslo as a spare, then the internet">
      </picture>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/access-dark.png">
        <img src="docs/images/access-light.png" alt="Access: two groups of people with their traffic, limits and end dates">
      </picture>
    </td>
  </tr>
  <tr>
    <td align="center">A route with a spare server</td>
    <td align="center">People, groups and limits</td>
  </tr>
</table>

## Protocols

| | Good for |
|---|---|
| **VLESS** with REALITY | The usual apps, no domain needed. It goes over XHTTP: everything through a few connections, because some networks stop a server that gets many. The plain one is there for apps without XHTTP. |
| **[Placebo](https://github.com/only-ports/placebo)** | Speed. It looks like a browser on an ordinary site and opens new sites fast. |
| **AmneziaWG** | A spare way in over UDP, where a network cuts what goes over TCP. |

One more protocol is [a folder with a few files](docs/modules.md) and no code.

## Start

There are no releases yet, so [build it](#build) first. To look around with made-up servers:

```bash
build/hopium serve --demo
```

For a real one you need a server with Debian 12 or Ubuntu 22.04 and later, x86_64 or arm64.

**In the browser.** Run this in a new folder, open the address it prints and follow the pages to a connected client:

```bash
hopium serve
```

[The panel](docs/panel.md) tells about Docker, a panel on another computer and a lost password.

**In the terminal.** In a new folder:

```bash
hopium init
```

It prints a command that lets Hopium into the server. Run it there, then:

```bash
hopium add server Warsaw 203.0.113.10
hopium add profile Anna
hopium apply
hopium link Anna --qr
```

Scan the code with v2rayNG, Happ or v2RayTun. [How to try everything](docs/try.md) goes on from here.

> [!IMPORTANT]
> Keep a copy of the folder `secrets`. All keys are made from it, without it everybody needs a new link.

## Limits

- The panel opens only at `localhost`: from another computer through SSH, or behind
  [a proxy that checks the login](docs/panel.md#a-proxy-in-front-that-checks-the-login).
- The Placebo app learns about changes by itself. Other apps do it with
  [one link that renews itself](docs/panel.md#one-link-that-renews-itself).
- It sees a block only from the network where it stands: a panel at home sees what you see at home.

## Docs

| | |
|---|---|
| [The panel](docs/panel.md) | the first run, Docker, backups, messages, a lost password |
| [Routes and rules](docs/routes.md) | several servers, spare ones, lists of sites, exits |
| [On a server](docs/server.md) | what Hopium puts there, how a change is applied and taken back |
| [The API](docs/api.md) | keys for programs and what they may do |
| [Modules](docs/modules.md) | how to describe a protocol |
| [hopium.example.yaml](hopium.example.yaml) | every field of the file |
| [Glossary](GLOSSARY.md) | what the words mean |

## Build

Go 1.27 and Node.js 24 or later. Placebo has to lie next to this folder, in `../placebo`.

```bash
./build.sh
```

The program is `build/hopium`.

<details>
<summary>Tests</summary>

```bash
go test ./...
```

The whole way on a real system, from an empty server to its removal, runs in Docker:

```bash
./internal/e2e/run.sh debian:12
```

Routes through three servers have a run of their own:

```bash
./internal/e2e/run.sh debian:12 TestRoutes
```

</details>

## License

[AGPL-3.0](LICENSE)
