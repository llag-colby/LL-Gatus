# Long-Lewis Ops

The new dashboard, running beside the current one. It shows the network, security
and the service desk in one place, for the TV, the desk and managers.

The current dashboard keeps doing all the checking and alerting. This one reads
its results, and reads SentinelOne for what the current one does not collect. It
never writes to either.

## Start it

On the box, with the current dashboard running:

```bash
cd ops && ./up.sh
```

Open `http://<box-ip>:8090`. Run the same command again after `./update.sh` to
update it. `./up.sh down` removes it; the current dashboard is not touched.

`S1_BASE_URL` and `S1_API_TOKEN` come from the same `.env` as the current
dashboard. Nothing else in that file reaches this container.

## Pages

| Address | For |
| --- | --- |
| `/` | What needs someone right now, and every site, server, share and app as a box |
| `/sites` | Every part of every site: internet, modems, firewall, switches, Wi-Fi, phones |
| `/security` | Threats, every computer, and what to patch first |
| `/desk` | The Jira queue, who closed what, and the SLA |
| `/servers` | Domain controllers, file shares and hosted apps |
| `/report` | The last 7 or 30 days, ready to print or save as a PDF |
| `/wall` | The TV. Also `/wall/security` and `/wall/desk` |

The TV takes `?rotate=30` to change screen every 30 seconds and `?theme=dark` or
`?theme=light`.

## What the colors mean

The whole box takes the color, and the frame around a site takes the site's.

| Color | |
| --- | --- |
| Green | Working |
| Yellow | Works, but look at it: one of two links down, a phone or switch off, a share nearly full, or no news |
| Red | Down. A site is red when every internet link is down |
| Grey | Not watched yet, or paused |

## Filling in a grey box

Click it. The current dashboard opens with the site and the row filled in, so
only the address is left to type (it asks for the edit token once). The box
turns green or red within about a minute.

A ping can also be added by hand under Settings, Pings in the current dashboard.
The name of the row decides which box it fills:

| Row name has | Box |
| --- | --- |
| `WAN 1`, `WAN 2` at the start | Internet |
| `Modem`, `ONT` | Modems |
| `Gateway`, `Firewall`, `Router` | Firewall |
| `Switch`, `Core`, `MDF`, `IDF` | Switches |
| `Wireless`, `Wi-Fi`, `Access point` | Wi-Fi |
| `Phones` | Phones |
| anything else | A box of its own |

Use `Gateway` and not `Firewall` at a site with a UniFi console, where
`Firewall` is already taken. Switches and access points of a UniFi site come from
its console and need no address.

A link that fails its ping for over ten minutes while the site's own UniFi
gateway still reports that uplink as up is shown yellow, "No ping", and not as an
outage. Letting the gateway answer pings clears it.

## Settings

Put these in front of `./up.sh`, for example `OPS_PORT=8091 ./up.sh`.

| Name | Default | |
| --- | --- | --- |
| `OPS_PORT` | `8090` | The port on the box |
| `OPS_HIDE` | `Hypervisors` | Groups to leave out, by name, separated by commas. `none` shows all |

Computers are put at a site by the public address they connect from, and then by
the letters their name starts with. If a store comes out wrong, copy
`config/sites.example.json` to `config/sites.json`, fill it in, and run
`./up.sh` and then `docker restart ll-ops`. Switches listed under `ignore` in
that file are left out, for one that was taken away but is still in UniFi.

## What it asks SentinelOne for

Three lists, all read-only:
computers every 10 minutes, threats of the last 30 days every 5 minutes, and
vulnerabilities every hour. If the token may not read one of them, that part of
the Security page says so and the rest keeps working.

## Sign-in

There is none, like the current dashboard. Anyone who can reach the port can see
computer names, who last used them, and which ones are vulnerable. Keep the port
on the IT network.

## Working on it

```bash
cd ops/web && npm ci && npm run build
```

```bash
node ops/dev/mock.mjs busy 8091
```

```bash
cd ops/server && ENGINE_URL=http://127.0.0.1:8091 S1_BASE_URL=http://127.0.0.1:8091 S1_API_TOKEN=demo go run .
```

The second command is a stand-in for the current dashboard and SentinelOne, with
made-up people and computers. It also takes `calm` and `outage`.

`go test ./...` in `ops/server` runs the tests. The server uses the Go standard
library only. This folder is its own Go module, so nothing in it is part of the
current dashboard's build.
