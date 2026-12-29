# The API

The pages of the panel use an API, and your programs can use the same one. Make a key in Settings, "Keys for programs". It is shown
once.

```bash
curl -H "Authorization: Bearer hopium_..." http://localhost:8737/api/v1/state
```

The panel answers only to the name `localhost`. A program on another computer comes in the same way as you do, through SSH.

## What a key may do

| | |
|---|---|
| look | everything that only reads, but no links of people |
| hand out access | the same, and profiles with their links |
| everything | all calls below except the ones for a human |

A key for handing out access can belong to one group. Then it sees only the people of this group and their routes, no servers, and
new profiles go into this group. It fits a bot for friends.

No key can open the settings, the journal and other keys, take a backup or remove a server. These need you and a code.

## Calls

Every path begins with `/api/v1`. The types are in [api.go](../internal/api/api.go), the list of calls is at its end.

Give access and get the links:

```bash
curl -X POST -H "Authorization: Bearer hopium_..." -H "Content-Type: application/json" \
  -d '{"name": "Anna", "group": "family-4t9d", "until": "", "traffic": "100 GB a month"}' http://localhost:8737/api/v1/profiles
```

```bash
curl -H "Authorization: Bearer hopium_..." http://localhost:8737/api/v1/profiles/anna-7k3f/links
```

A mistake is an answer with a status of 400 and more and a list of problems, each with a code that does not change:

```json
{"problems": [{"code": "until-wrong", "values": {"text": "soon"}}]}
```

There is no promise before version 1.0: a call may still change.
