# How to describe a protocol

A protocol is a folder with a few files and no code. [modules/vless](../modules/vless) is the shortest example.

| File | What it is |
|---|---|
| `module.yaml` | what the protocol is called, its fields and keys |
| `entry.json` | the entry on the server |
| `profile.json` | one profile at this entry |
| `link.txt` | what an app imports |
| `outbound.json` | how another server comes in here, only with `links` and `runs: xray` |

All but the first are templates of [Go](https://pkg.go.dev/text/template).

## module.yaml

```yaml
version: 1          # of this format
title: VLESS
about: One or two sentences for people.
runs: xray          # or gate
network: tcp        # or udp
also:               # optional: it listens on the same port of the other network too, but works without it
  network: udp
  field: http3      # the flag that turns this off
port: 443           # offered first
names: [site]       # optional, for tcp: the fields with the site that clients name in TLS, the first one that is set counts
edition: 2          # of the protocol itself, optional. When it changes, the owner reads that old apps need an update
links: 1            # other servers can come in through it, the highest number is taken first
phones: 3           # only when every phone needs a key of its own, at most 6
apps: [v2rayNG]
fields:             # what the owner can set in hopium.yaml
  site:
    type: site      # text, site, number, flag or choice
    hint: shown when it is missing or wrong
  fingerprint:
    type: choice
    options: [chrome, firefox]
    default: chrome # a field without a default is required, unless it says optional: true
keys:
  entry: {reality: x25519, short_id: hex}
  profile: {id: uuid}
```

A field of the type `site` is opened from the server before applying: it needs TLS 1.3 and a certificate that is not too
long. `checked: false` turns this off.

`xray` puts the entry into Xray. `gate` works only for protocols that the gate of Hopium has code for, now they are Placebo and AmneziaWG.

With `also` an entry gives way when another one has the port in that network: `.Also` is false then.

With `names` entries with different sites can stand on one port. The gate listens there, looks at the site that a client asks
for and passes the connection to its entry. Of the entries that the gate serves itself only one can stand on a port.

With `phones` a profile gets as many keys as that, and `link.txt` is the text of a file and not a link.

## Keys

Keys are made from the seed, the ids and the revision, so they are never stored in the file.

| Kind | Value |
|---|---|
| `uuid` | a UUID |
| `hex` | 16 hexadecimal digits |
| `secret` | 32 bytes in base64url |
| `x25519` | `.private` and `.public` in base64url |
| `wireguard` | the same in base64 |
| `p256` | `.private` in PKCS #8 and `.pin`, the hash of the public key |

## What templates know

| | Where |
|---|---|
| `.Fields.site` | everywhere |
| `.Entry.short_id`, `.Entry.reality.public` | everywhere |
| `.Also`, whether the second network is on | everywhere |
| `.Profile.id` | `profile.json`, `link.txt` |
| `.Address`, the address of a phone in the tunnel, only with `phones` | `profile.json`, `link.txt` |
| `.Host`, `.Port`, `.Title` | `link.txt` |
| `.Address`, `.Port`, and `.Profile` with the keys of the other server | `outbound.json` |

Functions: `json` for a value in JSON, `query` and `path` for parts of a link. `number .Entry.noise 0 16 32` takes a number
from 16 to 32 out of byte 0 of a `hex` key, so that every entry has its own and both sides have the same.

Hopium adds the port, the name and the list of clients of an Xray entry by itself.
