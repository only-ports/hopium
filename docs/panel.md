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
2. Add a server. You run one command there, the panel does the rest.
3. If the firewall of the server is closed, press "Open the ports". Some hosters have one more firewall in their control
   panel, that one only you can open.
4. Press "Connect a client" and scan two codes: one leads to the app, the other is the profile. The page says when the client
   has connected. The Placebo app is not in the stores yet: send its file to the phone and scan the code of Placebo or
   AmneziaWG, the app takes the other entries by itself.

The password is enough to come in. If you want more, turn on codes from an app in the settings, such as Aegis, 2FAS or Google
Authenticator, and make spare codes there. Each of them once replaces a code from the app.

## The panel is on another computer

Run this on your own computer and leave it open. It prints nothing:

```bash
ssh -N -o ExitOnForwardFailure=yes -L 8737:127.0.0.1:8737 root@your-server
```

Then open `http://localhost:8737` in your browser. At any other address the panel only explains this.

## A proxy in front that checks the login

If a proxy lets only you through, for example one with Authelia or Authentik, the panel does not have to ask for a password of its
own. Give both the same secret:

```bash
openssl rand -hex 32
```

The panel takes it from the variable `HOPIUM_PROXY_SECRET`, the proxy sends it with every request in the header
`Hopium-Proxy-Secret` and calls the panel `localhost`. In Caddy:

```
panel.example.org {
	forward_auth authelia:9091 {
		uri /api/authz/forward-auth
	}
	reverse_proxy hopium:8737 {
		header_up Host localhost
		header_up Hopium-Proxy-Secret {$HOPIUM_PROXY_SECRET}
		header_down Set-Cookie "$" "; Secure"
	}
}
```

- Whoever comes with the secret is the owner and is asked for nothing, not even before a server is removed. So the proxy has to
  check the login of every request, and nobody else may know the secret.
- Whoever comes past the proxy meets the usual login. A panel that has never had a password shows the page for the one-time code
  there.

## When the way in is lost

| | |
|---|---|
| The phone with the codes | `hopium reset-code`, it turns codes off |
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
| `panel.db` | your login, the journal, traffic |
| `versions` | every `hopium.yaml` that ever was |
| `backups` | encrypted copies of everything |

## Changes and going back

What you do with people and groups works at once. Changes of servers, routes and rules gather in a bar at the bottom of the
page. "Look and apply" shows what each server will get and how many people lose the connection for a second. "Drop all" goes
back to what the servers work by now.

Settings, History has every version with what has changed in it. Going back changes only the settings, servers follow when you
apply it. Three things never go back, or old links would work again: revisions of keys, permanent numbers and the list of
removed profiles.

In the terminal: `hopium history` and `hopium back`.

## Limits

A group and a profile can have a limit of traffic, for a month (from its first day, in UTC) or in all. The limit of a group is
common for everybody in it. The panel asks the servers every 5 minutes, so on a fast line a few gigabytes more may pass, and
while the panel is off nobody is counted out. Whoever has reached the limit can not connect any more, open connections live
until they close. End dates work without the panel: every server knows them itself.

Traffic is counted at the first server of a route only.

## Messages

The panel looks at the servers every 5 minutes and can tell you when one is silent, when access ends, when a limit is used up
or a list from the network has changed. It writes to Telegram through a bot of yours. When Telegram does not open from the
panel, the message goes through one of the servers.

A webhook gets a `POST` with JSON:

```json
{"event": "server-down", "values": {"name": "Warsaw"}, "at": 1798761600}
```

The header `Hopium-Signature` is `sha256=` and HMAC-SHA256 of the body in hex, with the key that the panel has shown once.

## One link that renews itself

Give an entry of Placebo your own domain: make an A record that leads to the server, put the entry on port 443 and type the name
into "Your own domain". The server gets a certificate from Let's Encrypt by itself, so you agree to its terms by this.

Then every profile has one link. In a browser it shows how to set a client up. In v2rayNG, Happ and other apps it is a
subscription: they come back every 6 hours and take new addresses and ports. Everybody else sees an ordinary site there.

- Such an app gets the entries of VLESS. Files of AmneziaWG are still handed out one by one, and the Placebo app does not need
  the link: it asks through any of its connections.
- When access has ended, the app shows that instead of the servers.
- The link lives on the first two servers with a domain. A new key of the profile makes a new link.
- Whoever breaks into such a server can use the profiles on all servers.

## Several entries on one port

Placebo, VLESS and VLESS XHTTP can stand on port 443 together: some networks let only the usual ports through. A client names a
site at the very beginning of a connection, and by it the server knows which entry is meant. So every entry on the port needs a site
of its own, the panel picks different ones. Only one entry of Placebo fits on a port. AmneziaWG works over UDP: on the
same number it takes the place of HTTP/3 of Placebo, so give it another port.

## When an entry is blocked

Every 10 minutes the panel comes in through every entry like a client and downloads a little. It tells apart an entry that does
not answer from one that begins and freezes, both look like a block when the server itself works. It sees only the network
where it stands, so a panel at home sees what you see at home. On a Mac the panel can not check VLESS. At an entry of Placebo it also says when
HTTP/3 does not get through.

To see whether it is online itself, the panel downloads the beginning of a list of packages of Debian or Ubuntu, and the same
through every entry.

The page of the server then offers another port, one more protocol, or another address. With another machine the keys stay: run
the usual command there, type its address and press "Install".

## Fine settings

A server and an entry of VLESS have a field for settings of Xray in YAML. They are laid over what Hopium has made: a named field
changes, `null` removes it, a list is replaced as a whole. In the file it is the field `xray`.

Hopium knows which fields may be there and stops at every other one. Xray itself would silently ignore a mistake in a name.
Addresses, keys, routes and counters are not among them, and neither is a log of the sites people open.

## Backups

Set a password in the settings, and the panel makes a copy every day and keeps the last 14. A copy has the keys of everything.
Download one from time to time and keep it on another machine, together with the password: without it nobody can open the copy.

A new panel takes the copy on its first page, "I have a backup". Servers and links stay the same, the login is the old one.
The terminal does it too:

```bash
hopium backup hopium.tar.gz.age
```

```bash
hopium restore hopium.tar.gz.age
```

Profiles that you made after the copy are not in it. The servers still know them, and the first "apply" would remove them:
look at the changes before you press it.

The file is a `tar.gz` encrypted with [age](https://age-encryption.org), `age -d` opens it without Hopium.

## What the panel can not do yet

It opens only at `localhost` and has no domain of its own. Programs use [the API](api.md).

The Placebo app [learns about changes by itself](server.md#what-clients-learn-by-themselves). Other apps do it only with
[one link that renews itself](#one-link-that-renews-itself), otherwise a person needs a new link after a new address or port.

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
