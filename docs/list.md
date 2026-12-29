# How an app asks for the list of its servers

A profile often has several entries: other protocols, other ports, other servers. An app that has one of them can get the rest
and later ask what has changed. It works through Placebo and AmneziaWG, both are served by the gate of Hopium.

Open a TCP connection **through the entry** to `192.0.0.8:80` and send one request:

```http
GET /list?phone=2 HTTP/1.1
Host: 192.0.0.8
Authorization: Bearer 4f0c...
```

- `192.0.0.8` is a dummy address by RFC 7600. The gate answers there itself, on the internet nothing does. A server without
  Hopium refuses the connection or does not answer, that means there is no list.
- The bearer is HMAC-SHA256 in hex. The message is `list of servers`, the key is the 32 bytes of the key of the profile: the
  one from the `placebo://` link, or `PresharedKey` from the file of AmneziaWG. So other programs behind the same connection
  get nothing.
- `phone` is the number of the phone, from 1 to 3. Every phone has its own key of AmneziaWG. Through AmneziaWG the gate knows
  the number itself. Through Placebo name the one you have learned before, or leave it out, then files of AmneziaWG are not in
  the answer.

The answer is 403 for a wrong proof, 404 when there is no list, or:

```json
{
  "id": "anna-7k3f@5d1c09aa31be",
  "title": "Anna",
  "until": "2027-03-01",
  "phone": 2,
  "this": "warsaw-1a2b/amneziawg-3c4d/home-5e6f",
  "servers": [
    {"id": "warsaw-1a2b/amneziawg-3c4d/home-5e6f", "title": "Home AmneziaWG", "text": "[Interface]\n..."},
    {"id": "warsaw-1a2b/placebo-7a8b/home-5e6f", "title": "Home Placebo", "text": "placebo://..."}
  ]
}
```

| | |
|---|---|
| `id` | the profile, different in every fleet |
| `until` | the last day of the access, if it has one |
| `this` | the entry the request came through |
| `servers[].id` | stays when a port, an address or a site changes, so an app knows what to replace |
| `servers[].text` | a link or the text of a file, the same that the panel gives out |

An app must not let its own users reach `192.0.0.8` through the tunnel.
