# What Hopium does on a server

It connects over SSH as root, or as a user with `sudo` that asks no password. The first time you confirm the fingerprint of
the server. If the server shows another key later, Hopium stops.

## What is there

| | |
|---|---|
| `hopium-node-xray`, `hopium-node-gate` | two services |
| `hopium-node` | the user they run as, without rights and without a shell |
| `/etc/hopium-node` | their settings, the applied description and a list of who has access |
| `/usr/local/lib/hopium-node` | the programs |
| `/var/lib/hopium-node` | the certificate, when an entry has a domain |

Nothing else is changed: no firewall, no system settings, no other programs. When a port is taken, Hopium names the program
and stops. When a port does not answer from outside or BBR is off, it says what to do.

The panel in the browser has a button for both, and only these buttons change something else: "Open the ports" adds rules to
ufw or firewalld, "Turn on BBR" writes a file into `/etc/sysctl.d`.

Removing the server deletes everything from the table. BBR and the open ports stay as they are.

## How a change is applied

1. Hopium reads the state of the server and shows a plan.
2. The new settings are checked by the new programs before anything is replaced.
3. Files are replaced and the services that need it are restarted.
4. If a port does not open or a service does not start, the old files come back and the old services start.

If the server has changed since the plan was made, nothing is done.

The script on the server says what it is doing, and the page of the server shows every step while it goes and after that.

## What clients learn by themselves

The gate of a server knows the list of every profile: all its entries, also those on other servers. The
[Placebo app](https://github.com/only-ports/placebo-app) asks for it through an open connection of Placebo or AmneziaWG, so
there is no other port and no address that a stranger could find. When you add a server or change a port, the app takes the
new list while at least one of the old entries still works. Links that were given out before start to do this too.

- A change is in the lists only after it was applied on its server.
- The lists hold keys of other servers, so at most two servers have them: the first two in the file with an entry of Placebo
  or AmneziaWG. Whoever breaks into one of these can use the profiles on all servers.
- `replace-keys` cuts the old link off at once. With it the way to the list is gone too, so that person needs the new link.
- An entry of VLESS can be in a list, but the list can not be asked for through it.
- The gate writes down when an app of a profile has taken the list and which one, in `/run/hopium-node`. So the panel can show
  who still has the old settings.

[How an app asks](list.md) is for those who write one.

## What a server knows about the others

A server in the middle of a route has a key for the entry of the next one, and the next one knows only that server and what to
do with its traffic: no routes, no people. Logins of exits lie on the servers that use them.

## What restarts and what does not

Adding and removing people, new keys and end dates work in the running programs. Everything else restarts Xray, the gate or
both, and the plan says how many profiles lose their connection for a second.

`add profile`, `remove profile` and `replace-keys` are applied at once. Other changes in the file wait for `hopium apply` and
do not go along.

When a server does not answer, the change stays in the file and Hopium says that the old keys still work there.

A connection that is already open by VLESS lives on until it closes, also after its profile was removed. New ones are
refused. Placebo and AmneziaWG close it at once.

## The site of a VLESS entry

An entry stands behind the site of somebody else. Hopium checks it twice: from the server before applying, and from your
machine afterwards. Some networks cut connections that go under a famous name to a place where this site does not live. Then
the entry works in one network and hangs in another, and only a different site helps. Turn off a VPN on your machine before
applying, or this check says nothing about your own network.

Some networks also stop new connections to a server for a while when there are many of them in a short time. Plain VLESS
opens one for almost every site and suffers from this. VLESS over XHTTP and Placebo keep one or two. A new server gets
VLESS over XHTTP (`vless-xhttp`), the plain one (`vless`) is for apps that do not know XHTTP:

```bash
hopium add server NAME ADDRESS --protocol vless
hopium add entry SERVER vless
```

The stop can cover the whole port: then even a plain connection to it hangs from that network, while other ports of the
server and other networks work. It goes away by itself, in our case after several minutes. Before changing anything,
compare with another network and wait.

On a port other than 443 a stranger names the port in the request, and some sites stay silent or answer differently then.
Check your site with `curl -I -H "Host: www.example.com:8443" https://www.example.com/`: the answer has to be the same as
without the header.

## Placebo and HTTP/3

An entry of Placebo listens on its port for TCP and for UDP. Small things go by HTTP/3 over UDP and big downloads by HTTP/2 over
TCP, the app chooses by itself. Open both in the firewall of the server and in the control panel of the hoster. Where UDP does not
get through, everything goes by HTTP/2 after a third of a second: it works, only sites open slower where packets are lost.

- AmneziaWG on the same number of a port needs UDP for itself, so Placebo goes without HTTP/3 there. Hopium chooses ports for
  new entries so that this does not happen. If you have both on one port, move one of them.
- `http3: false` at an entry in `hopium.yaml` turns HTTP/3 off.
- A new version of the protocol comes with a new version of Hopium. Before you apply it, the plan says that older apps have to
  be updated: until then they go on through entries of other protocols, if there are any.

## AmneziaWG

It needs no module of the kernel and no rules of a firewall: the gate takes the packets apart itself and gives the
connections to Xray, so the same rules hold for it as for the others.

It goes over UDP, so it may stand on the same number of a port as an entry over TCP. Hopium can not check from your machine
that UDP is open. When a client does not connect, look into the control panel of the hoster first.

Two clients with the same file push each other out, so a profile has a file for each of three clients. The files hold keys:
hand them over like a password. After `replace-keys` or another port, `mtu` or `dns` they have to be handed out again.

Connections end at the gate and start anew there. On a line that loses packets a big download may be slower than by Placebo or
VLESS on a server with BBR, because the network inside the gate has no BBR.

## The end of access

The last day counts to its end, in UTC. The gate takes the access away by itself, Hopium does not have to run. After a
restart of the server it stays closed.

## Where people can not go

Addresses of the server itself, private networks and the metadata of clouds are closed for everybody. The public address of
the server is open: its owner needs SSH.
