# Hopium

Hopium runs your own proxy servers. You add servers and people in the browser or in one file, `hopium.yaml`, and Hopium
installs Xray and its own gate on the servers over SSH. Nothing of the panel runs there.

- **VLESS** with REALITY needs no domain and works with the usual apps. It goes over XHTTP: everything through a few
  connections, because some networks stop a server that gets many. The plain one is there for apps without XHTTP.
- **[Placebo](https://github.com/only-ports/placebo)** looks like a browser on an ordinary site and opens new sites fast.
- **AmneziaWG** is a VPN over UDP, a spare way in where a network cuts what goes over TCP.
- **[Routes](docs/routes.md)** go through one server or several, with spare ones and rules for sites.
- Groups with common routes, limits of traffic and end dates.
- People come and go without a restart: nobody else loses a connection.
- A change that does not start is taken back, the server stays as it was.

This is an early version.

## Start

You need a server with Debian 12 or Ubuntu 22.04 and later, x86_64 or arm64.

[Build](#build) the program first.

**In the browser.** Run this in a new folder, open the address it prints and follow the pages to a connected phone:

```bash
hopium serve
```

`hopium serve --demo` shows the same with made-up servers. [The panel](docs/panel.md) tells about Docker, a panel on another
computer and a lost password.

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

Keep a copy of the folder `secrets`. All keys are made from it, without it everybody needs a new link. `hopium.yaml` holds
no secrets, it can live in git. The browser and the terminal work with the same folder.

## Build

Go 1.27 and Node.js 24 or later. Placebo has to lie next to this folder, in `../placebo`.

```bash
./build.sh
```

The program is `build/hopium`.

## Tests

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

## More

- [The panel in the browser](docs/panel.md)
- [Routes and rules](docs/routes.md)
- [The API](docs/api.md)
- [Every field of the file](hopium.example.yaml)
- [What Hopium does on a server](docs/server.md)
- [How to describe a protocol](docs/modules.md)
- [Words](GLOSSARY.md)

Hopium is free software under the [AGPL-3.0](LICENSE).
