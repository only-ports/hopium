# Routes and rules

A route says which servers traffic goes through and where it comes out. People choose between their routes in the app.

```yaml
routes:
  far-8w1z:
    name: Far
    places:
      - warsaw-4f2k
      - [paris-9k3w, oslo-2n7b]
    rules:
      - {filter: ads-7m4q, block: true}
      - {filter: video-1b8n, leave: first}
    rest: {leave: last}
```

Clients connect to Warsaw. Traffic goes on to Paris and comes out there. When Paris is silent, Oslo takes over.

## Places and spares

A place has one server or several. The first one that works carries the traffic, the others are spare.

- **At the first place** the app chooses: a profile has entries of all its servers. The Placebo app changes over by itself.
- **At the next places** the server before them chooses. It asks every one of them for a small page each 20 seconds, so a
  spare takes over in about 15 seconds. When the first server is back, new connections go to it again.
- **When nobody at a place works,** connections break. Traffic never leaves earlier by itself.

A server comes in to the next one through an entry that people use too, with a key of its own. VLESS XHTTP is taken first: with
40 ms between two servers a new site opens in 130 ms, over plain VLESS in 300. Then come VLESS and Placebo. `links: true` at an
entry makes it the one that is taken, for example Placebo where a network does not let VLESS through. Every server after the
first place needs one of the three.

## Rules

A rule is a list of sites and what to do with it:

| | |
|---|---|
| `block: true` | the site does not open |
| `leave: first` | out at the first server |
| `leave: last` | out at the last place, as if there were no rule |
| `leave: paris-9k3w` | out at exactly this server, without a spare |
| `exit: office-5r7t` | out through an exit |

The first rule that fits counts. `rest` is for what no rule knows. Rules that several routes share go into `rule_sets`, a route
names a set in the same list.

`hopium where Far youtube.com` tells which rule fits a site and where it comes out. The page of a route shows the same.

Rules are looked at by the first server only. It learns the name of a site from the beginning of a connection when the app
sends only an address. The names of some sites are hidden from it by ECH, then only rules by addresses work.

## Lists of sites

```yaml
filters:
  video-1b8n:
    name: Video
    sites: [example.net, "full:www.example.com", "geosite:youtube"]
    addresses: [198.51.100.0/24, "geoip:telegram"]
  ads-7m4q:
    name: Advertising
    url: https://example.com/ads.txt
```

| | |
|---|---|
| `example.net` | the site and everything under it |
| `full:www.example.com` | exactly this name |
| `keyword:ads` | a word anywhere in the name |
| `regexp:^ads\d` | a regular expression |
| `geosite:youtube`, `geoip:telegram` | a ready list, about 1700 of them come with Xray |

A long list lies in a file next to `hopium.yaml` (`file: work.txt`) or comes from the network (`url`). It has one site or
address in a line, lists for a hosts file and simple lists of ad blockers fit too. The panel looks at the network once a day,
`hopium lists` does it at once. A new list waits until you apply it, because that breaks connections for a second.

## Exits

Besides its own address a server can send traffic through a proxy (`socks`, `http`) or from one more address of its own
(`address`).

- When an exit does not answer, connections break.
- An HTTP proxy does not carry UDP.
- What goes to a proxy on another machine is not encrypted on the way.
- Logins of proxies lie in `secrets/exits.json`, never in `hopium.yaml`. The panel writes them.

## Order of changes

`hopium apply` changes the servers that receive traffic before those that send it, so a new route works from its first
second. When a server fails, it goes back to its old settings and the next ones are not touched.
