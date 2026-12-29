# The panel in the browser

The panel is a part of the program `hopium`. It works with the same file `hopium.yaml` as the commands in the terminal, so
you can use both. It runs on your computer or on a server of yours, and it opens only at `http://localhost:8737`, because it
holds the keys of all your servers.

To look around without a server, run `hopium serve --demo`. The servers in it are made up.

## Start it without Docker

In the folder of your fleet, a new one or the one you have:

```bash
hopium serve
```

It prints the address and the one-time code.

## Start it with Docker

Take Docker 28.3.3 or later: in older versions a neighbor in the same network may reach a port that is open only for
`localhost`. [Build the image](#build-the-image) first.

```bash
docker run -d --name hopium --restart unless-stopped -p 127.0.0.1:8737:8737 -v hopium:/data hopium
```

```bash
docker exec hopium hopium code
```

The second command shows the address and the one-time code. Do not publish the port as `-p 8737:8737`, that opens it to
everybody.

## The first time

1. Open `http://localhost:8737`, type the one-time code and choose a password.
2. Scan the QR code with an app for one-time codes, such as Aegis, 2FAS or Google Authenticator, and type a code from it.
3. Add a server. You run one command there, the panel does the rest.
4. If the firewall of the server is closed, press "Open the ports". Some hosters have one more firewall in their control
   panel, that one only you can open.
5. Press "Connect a phone" and scan two codes: one leads to the app, the other is the profile. The page says when the phone
   has connected. The Placebo app is not in the stores yet: send its file to the phone and scan the code of Placebo or
   AmneziaWG, the app takes the other entries by itself.

Then make spare codes in the settings. Each of them once replaces a code from the app.

## The panel is on another computer

Run this on your own computer and leave it open. It prints nothing:

```bash
ssh -N -o ExitOnForwardFailure=yes -L 8737:127.0.0.1:8737 root@your-server
```

Then open `http://localhost:8737` in your browser. At any other address the panel only explains this.

## When the way in is lost

| | |
|---|---|
| The phone with the codes | `hopium reset-code` |
| The password | `hopium reset-password` |

With Docker they start with `docker exec -it hopium`, for example `docker exec -it hopium hopium reset-code`. Both log out
all browsers.

## Another port

Name it to the program, then everything it prints is right:

```bash
hopium serve --listen localhost:9000
```

With Docker, the port stands in three places:

```bash
docker run -d --name hopium --restart unless-stopped -p 127.0.0.1:9000:9000 -e HOPIUM_LISTEN=0.0.0.0:9000 -v hopium:/data hopium
```

## What to keep

Everything is in one folder, `/data` in Docker:

| | |
|---|---|
| `hopium.yaml` | servers, entries and people |
| `secrets` | the seed of all keys and the SSH key, without them everybody needs a new link |
| `panel.db` | your login, the journal and who has connected |

This version makes no backups. Copy the folder yourself while the panel is stopped, and keep the copy like a password.

## What the panel can not do yet

It has no chains of servers, no rules for sites, no domain of its own and no access for programs. Only the
Placebo app [learns about changes by itself](server.md#what-phones-learn-by-themselves). In other apps a profile is an
ordinary link: after a new address or port the person needs a new one.

## Build the image

Placebo has to lie next to this folder, in `../placebo`. Docker needs its plugin `buildx`.

```bash
docker buildx build --build-context placebo=../placebo -t hopium .
```

## Work on the pages

They are in `web`: Svelte, and one file with the whole look, `web/src/style.css`. Start the demo, and next to it the pages
with live reload at `http://localhost:5173`:

```bash
./build.sh && build/hopium serve --demo
```

```bash
cd web && npm run dev
```

A new language is a file in `web/src/texts`. `go test ./web` finds what is missing in it or does not fit.
