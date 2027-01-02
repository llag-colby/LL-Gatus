#!/usr/bin/env python3
"""
unifi_collector.py — push-based UniFi monitor for LL-Gatus.

Same shape as phone_collector.py: Gatus never calls UniFi. This script reads
Ubiquiti's **cloud** Site Manager API and pushes two rows per site into Gatus.

  Firewall row  (key: firewall_<site-slug>)
      The site's gateway and its WAN uplinks. Healthy when every enabled WAN is
      plugged, degraded when at least one is up but not all, down when the
      gateway is offline or every WAN is down.

  Wireless row  (key: wireless_<site-slug>)
      The site's access points and clients. Healthy when every AP is online,
      degraded when some are offline or tx-retry is high, down when no AP is up.

Why the cloud API
-----------------
    Base:   https://api.ui.com
    Auth:   X-API-KEY: <key from unifi.ui.com>

A key from unifi.ui.com is global: one credential covers every console on the
account, and the collector needs no route to any store's LAN. That matters here
because the box running this is not on the rooftop networks. The per-console
Integration API (https://<console>/proxy/network/integration/v1/...) is the
alternative and needs LAN reachability per site, so it is not used.

Three calls per sweep serve every site:

    GET /v1/hosts     consoles, incl. reportedState.wans and hardware.shortname
    GET /v1/sites     per-site statistics.counts + percentages.txRetry
    GET /v1/devices   per-host device list with online/offline status

Two things worth knowing about the data
---------------------------------------
  * Only *gateway* hardware has real WAN uplinks. A CloudKey, an NVR or a UOS
    Server also reports a `wans` array, but it is just that box's management
    NIC — Decatur's CloudKey "WAN" is 10.10.1.26, a LAN address. Reporting those
    as firewall uplinks would invent a firewall that isn't there, so hosts are
    filtered to gateway models and a site with no gateway pushes no firewall row.
  * AP counts come from the site's own `statistics.counts` (authoritative), not
    from classifying models in the device list. The device list is used only to
    name which APs are offline.

Run modes
---------
  python3 unifi_collector.py            # one sweep, then exit
  LOOP=1 python3 unifi_collector.py     # daemon: sweep every 30-60s (jittered)

Env
---
  UNIFI_API_KEY                         global Site Manager key (required)
  UNIFI_PUSH_TOKEN or PHONES_PUSH_TOKEN push token (matches config.yaml)
  GATUS_PUSH_BASE                       default http://localhost:8080
  LOOP, SWEEP_MIN, SWEEP_MAX
"""

import json
import os
import random
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

API_BASE = "https://api.ui.com"
HTTP_TIMEOUT = 25

# --------------------------------------------------------------------------- #
# Dashboard rows. `gateway_host` and `wireless_host` match a console's name in
# /v1/hosts (exact first, then substring). gateway_host=None means the site has
# no UniFi gateway, so no Firewall row is pushed for it.
#
# Keys must match config.yaml: slug(group)_slug(name).
#   group "Firewall" + name "Decatur GMC" -> firewall_decatur-gmc
# Console name in UniFi -> the dashboard card it belongs to. Only needed when
# the two differ; anything not listed uses the console's own name. Name a
# console after its site and it wires itself up with no entry here.
SITE_ALIASES = {
    # "BA-DCU-FWE-KIA": "Decatur KIA",
}

# Console names to ignore entirely, comma separated. Recorders and standalone
# cameras register as hosts but are not a site.
SKIP_CONSOLES = set(
    n.strip() for n in os.environ.get("UNIFI_SKIP_CONSOLES", "").split(",") if n.strip()
)

# Console hardware that actually routes traffic. Everything else (UCKP CloudKey,
# UNVR recorder, UOSSERVER) is a controller whose `wans` entry is a management
# NIC, not an internet uplink.
GATEWAY_PREFIXES = ("UDM", "UDR", "UXG", "UCG", "USG", "UDW")
NOT_GATEWAY = {"UCKP", "UCKG2", "UCK", "UNVR", "UNVRPRO", "UOSSERVER"}

# Device shortname prefixes that are NOT wireless, used only to name offline APs.
NON_WIRELESS_PREFIXES = ("US", "UCK", "UNVR", "UDM", "UDR", "UXG", "UCG",
                         "UOSSERVER", "UVC", "UA-", "UP ", "UP-")

# Switch shortnames start with US (US24P250, USL16P, USPM24P). So do a few
# things that are not switches: old gateways, power strips and backup power.
NOT_SWITCH_PREFIXES = ("USG", "USPPDU", "USPRPS")

# tx-retry above this on a site's wireless counts as degraded.
TX_RETRY_DEGRADED_PCT = float(os.environ.get("UNIFI_TX_RETRY_DEGRADED_PCT", "20"))


# --------------------------------------------------------------------------- #
def load_dotenv():
    here = os.path.dirname(os.path.abspath(__file__))
    for path in (os.path.join(here, ".env"), os.path.join(here, "..", ".env")):
        if os.path.isfile(path):
            with open(path, "r", encoding="utf-8") as fh:
                for raw in fh:
                    line = raw.strip()
                    if line and not line.startswith("#") and "=" in line:
                        k, v = line.split("=", 1)
                        os.environ.setdefault(k.strip(), v.strip())
            return


def api(path, key):
    req = urllib.request.Request(API_BASE + path,
                                 headers={"X-API-KEY": key, "Accept": "application/json"})
    with urllib.request.urlopen(req, timeout=HTTP_TIMEOUT) as resp:
        if resp.getcode() != 200:
            raise ValueError(f"{path} -> HTTP {resp.getcode()}")
        return json.loads(resp.read())


def push(url, token, body=None):
    headers = {"Authorization": f"Bearer {token}"}
    data = None
    if body is not None:
        headers["Content-Type"] = "application/json"
        data = json.dumps(body).encode()
    req = urllib.request.Request(url, headers=headers, method="POST", data=data)
    with urllib.request.urlopen(req, timeout=HTTP_TIMEOUT) as resp:
        return resp.getcode()


def sanitize(s):
    """Mirror of sanitize() in config/key/key.go.

    A dashboard key is sanitize(group) + "_" + sanitize(name). This has to match
    the Go side character for character or every push 404s, so keep the two in
    step if that function ever gains a rule.
    """
    s = (s or "").strip().lower()
    for ch in ("/", "_", ".", ",", " ", "#", "+", "&"):
        s = s.replace(ch, "-")
    return s


def discover_sites(estate):
    """Turn every console on the account into a site, giving each only the rows
    it can actually fill.

    This replaces a hand-maintained table. A site got a Firewall row if somebody
    had typed a gateway_host and a Wireless row if somebody had typed a
    wireless_host, so a newly adopted console stayed invisible until a human
    noticed. The two deliberate suppressions in that table (Alabaster has no
    adopted APs; Ivory Tower used to be a controller with no WAN of its own)
    also had to be maintained by hand. Deriving both from the data reproduces
    those suppressions on its own and undoes them the moment the hardware
    changes underneath.
    """
    sites = []
    for host in estate.hosts:
        name = Estate._name(host)
        if not name or name in SKIP_CONSOLES:
            continue
        label = SITE_ALIASES.get(name, name)
        wans = [w for w in ((host.get("reportedState") or {}).get("wans") or [])
                if w.get("enabled", True)]
        devices = estate.devices_for_host(host)
        sites.append({
            "label": label,
            "slug": sanitize(label),
            "console": name,
            # A Firewall row needs a box that routes. Deliberately NOT gated on
            # having an enabled WAN as well: a gateway whose uplinks have all
            # been disabled would then lose its row and go quiet, showing stale
            # bars instead of a fault. collect_firewall reports that case as
            # down, which is what it is.
            "gateway_host": name if is_gateway(host) else None,
            # A Wireless row needs at least one adopted wireless device. An
            # always-empty row reads as an outage, which is exactly why
            # Alabaster never had one.
            "wireless_host": name if any(is_wireless(d) for d in devices) else None,
        })
    sites.sort(key=lambda site: site["label"].lower())

    # Two consoles can sanitize to one slug ("Decatur KIA" and "Decatur-KIA",
    # or an alias colliding with another console's own name). Both would push to
    # the same key and the last would win, silently, showing one site's devices
    # under the other's name.
    seen = {}
    unique = []
    for site in sites:
        clash = seen.get(site["slug"])
        if clash:
            print(f"WARN: consoles {clash!r} and {site['console']!r} both map to "
                  f"slug {site['slug']!r}; ignoring {site['console']!r}. Set a "
                  f"SITE_ALIASES entry to separate them.", file=sys.stderr)
            continue
        seen[site["slug"]] = site["console"]
        unique.append(site)
    return unique


def fetch_uplink_settings(base, key):
    """How many uplinks this site is expected to have carrying traffic.

    0 means auto: expect exactly the ports that are plugged in, so an empty WAN2
    is not a permanent amber. Operator-set, persisted server side and polled
    once per row per sweep, the same shape as the phones collector's thresholds.
    Best effort: any error falls back to auto rather than failing the row.
    """
    safe_key = urllib.parse.quote(key, safe="")
    try:
        req = urllib.request.Request(f"{base}/api/v1/unifi/{safe_key}/settings",
                                     headers={"Accept": "application/json"})
        with urllib.request.urlopen(req, timeout=HTTP_TIMEOUT) as resp:
            data = json.loads(resp.read())
        return int((data.get("effective") or {}).get("expectedWans") or 0)
    except urllib.error.HTTPError as exc:
        # Falling back to auto is right, but doing it silently is not: the
        # symptom is "I set expected WANs to 2 and the row is still green".
        # HTTPError subclasses URLError, so this has to be caught first.
        print(f"WARN: cannot read uplink settings for {key} (HTTP {exc.code}), "
              f"falling back to auto", file=sys.stderr)
        return 0
    except (urllib.error.URLError, OSError, ValueError, TypeError, AttributeError):
        return 0


# What the wireless row uses when Gatus cannot be asked: the rules this collector
# applied before they were operator-settable. Keep in step with
# defaultWirelessThresholds in api/unifi_wireless_settings.go.
DEFAULT_WIRELESS_RULES = {"degradedAt": 1, "downAt": 0,
                          "txRetryPct": TX_RETRY_DEGRADED_PCT, "ignored": frozenset()}


def fetch_wireless_rules(base, key):
    """Operator-set wireless thresholds and ignored APs for one wireless row.

    degradedAt / downAt count offline APs that are NOT ignored; downAt 0 means
    down only when every counted AP is offline. txRetryPct 0 turns the tx-retry
    check off. ignored holds lowered MACs (or names, for an AP with no MAC).
    Best effort: any error falls back to DEFAULT_WIRELESS_RULES, loudly.
    """
    safe_key = urllib.parse.quote(key, safe="")
    try:
        req = urllib.request.Request(f"{base}/api/v1/unifi/{safe_key}/wireless-settings",
                                     headers={"Accept": "application/json"})
        with urllib.request.urlopen(req, timeout=HTTP_TIMEOUT) as resp:
            data = json.loads(resp.read())
        eff = data.get("effective") or {}
        return {
            "degradedAt": max(1, int(eff.get("degradedAt") or 1)),
            "downAt": max(0, int(eff.get("downAt") or 0)),
            "txRetryPct": float(eff.get("txRetryPct") or 0),
            "ignored": frozenset(str(i).strip().lower()
                                 for i in (data.get("ignored") or []) if str(i).strip()),
        }
    except urllib.error.HTTPError as exc:
        print(f"WARN: cannot read wireless settings for {key} (HTTP {exc.code}), "
              f"using defaults", file=sys.stderr)
    except (urllib.error.URLError, OSError, ValueError, TypeError, AttributeError) as exc:
        print(f"WARN: cannot read wireless settings for {key} ({exc}), using defaults",
              file=sys.stderr)
    return dict(DEFAULT_WIRELESS_RULES)


def ap_id(device):
    """The id an operator ignores an AP by: its MAC, or its name without one."""
    return str(device.get("mac") or device.get("name") or "").strip().lower()


SITE_CACHE_PATH = os.environ.get("UNIFI_SITE_CACHE",
                                 os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                              ".unifi_sites.json"))


def save_site_cache(rows):
    """Remember which rows discovery produced, so the next sweep can black them
    out if the cloud API has gone away.

    This is a cache, not a baseline: it is overwritten wholesale by every
    successful sweep and never accumulates. It exists only so that the
    "nothing reported" contract survives a restart.
    """
    try:
        payload = [{"kind": kind, "slug": site["slug"], "label": site["label"]}
                   for kind, site in rows]
        with open(SITE_CACHE_PATH, "w", encoding="utf-8") as fh:
            json.dump(payload, fh)
    except (OSError, TypeError, ValueError) as exc:
        print(f"WARN: cannot write site cache: {exc}", file=sys.stderr)


def load_site_cache():
    try:
        with open(SITE_CACHE_PATH, "r", encoding="utf-8") as fh:
            data = json.load(fh)
        return [(r["kind"], {"slug": r["slug"], "label": r.get("label") or r["slug"]})
                for r in data if r.get("kind") in COLLECTORS and r.get("slug")]
    except (OSError, ValueError, KeyError, TypeError):
        return []


def known_rows(base):
    """Rows Gatus already holds a UniFi snapshot for.

    Used only when the cloud API is unreachable: discovery returns nothing then,
    and without this every row would keep showing stale data instead of going
    black. Reading them back means a dead API still reports "nothing reported"
    against exactly the rows that existed a minute ago.
    """
    try:
        req = urllib.request.Request(f"{base}/api/v1/unifi",
                                     headers={"Accept": "application/json"})
        with urllib.request.urlopen(req, timeout=HTTP_TIMEOUT) as resp:
            data = json.loads(resp.read()) or {}
        rows = []
        for key, snap in data.items():
            kind, _, slug = key.partition("_")
            if kind in COLLECTORS and slug:
                rows.append((kind, {"slug": slug,
                                    "label": (snap or {}).get("site") or slug}))
        return sorted(rows, key=lambda r: (r[1]["label"].lower(), r[0]))
    except (urllib.error.URLError, OSError, ValueError, AttributeError) as exc:
        print(f"WARN: cannot read back known rows: {exc}", file=sys.stderr)
        return []


def render_unregistered_yaml(rows, token_var="PHONES_PUSH_TOKEN"):
    """A paste-ready external-endpoints block for consoles Gatus does not know.

    Gatus cannot register an external endpoint at runtime: the push handler
    looks the key up in the parsed config and 404s if it is absent, and
    config.yaml is baked into the image, so the file-watcher can never see a
    change. Discovery therefore stops at telling you exactly what to add.
    """
    out = ["",
           f"WARN: {len(rows)} UniFi row(s) have no external-endpoint in config.yaml and",
           "      were rejected with 404. Gatus cannot create these at runtime. Paste",
           "      this into the external-endpoints section of config.yaml, then run",
           "      `docker compose down && docker compose up -d`:",
           ""]
    for kind, site in rows:
        out.append(f"  - name: {site['label']}")
        out.append(f"    group: {kind.capitalize()}")
        # Whichever variable this deployment actually pushes with. Emitting the
        # wrong one turns a 404 into a 401, which is a worse failure and one
        # this block will not re-diagnose.
        out.append(f'    token: "${{{token_var}}}"')
    out.append("")
    return "\n".join(out)


def num(value, digits=1):
    try:
        return round(float(value), digits)
    except (TypeError, ValueError):
        return None


# --------------------------------------------------------------------------- #
class Estate:
    """One snapshot of the whole UniFi account: hosts, sites and devices."""

    def __init__(self, key):
        self.hosts = api("/v1/hosts", key).get("data") or []
        self.sites = api("/v1/sites", key).get("data") or []
        self.devices = api("/v1/devices", key).get("data") or []

    @staticmethod
    def _name(host):
        return str((host.get("reportedState") or {}).get("name") or "").strip()

    def host_by_name(self, wanted):
        """Exact name match, then substring, both case-insensitive."""
        if not wanted:
            return None
        w = wanted.strip().lower()
        for host in self.hosts:
            if self._name(host).lower() == w:
                return host
        for host in self.hosts:
            name = self._name(host).lower()
            if name and (w in name or name in w):
                return host
        return None

    def site_for_host(self, host):
        """The site record belonging to a console."""
        if not host:
            return None
        hid = host.get("id")
        for site in self.sites:
            if site.get("hostId") == hid:
                return site
        return None

    def devices_for_host(self, host):
        if not host:
            return []
        hid = host.get("id")
        for group in self.devices:
            if group.get("hostId") == hid:
                return group.get("devices") or []
        return []


def is_gateway(host):
    shortname = str(((host.get("reportedState") or {}).get("hardware") or {})
                    .get("shortname") or "").upper()
    if not shortname or shortname in NOT_GATEWAY:
        return False
    return shortname.startswith(GATEWAY_PREFIXES)


def is_wireless(device):
    if str(device.get("productLine") or "network").lower() != "network":
        return False
    shortname = str(device.get("shortname") or device.get("model") or "").upper()
    if not shortname or device.get("isConsole"):
        return False
    return not shortname.startswith(NON_WIRELESS_PREFIXES)


def is_switch(device):
    if str(device.get("productLine") or "network").lower() != "network":
        return False
    shortname = str(device.get("shortname") or device.get("model") or "").upper()
    return shortname.startswith("US") and not shortname.startswith(NOT_SWITCH_PREFIXES)


def device_roster(devices, is_ignored=lambda d: False):
    """Everything adopted to a console, radios first, then by name."""
    return sorted(
        ({
            "name": d.get("name") or d.get("model") or d.get("mac") or "?",
            "model": d.get("shortname") or d.get("model") or "",
            "ip": d.get("ip") or "",
            "state": str(d.get("status") or "").upper(),
            "version": d.get("version") or "",
            "firmware": d.get("firmwareStatus") or "",
            "since": d.get("startupTime") or "",
            "mac": d.get("mac") or "",
            "wireless": is_wireless(d),
            "switch": is_switch(d),
            "ignored": is_wireless(d) and is_ignored(d),
        } for d in devices),
        key=lambda d: (not d["wireless"], d["name"].lower()),
    )


# --------------------------------------------------------------------------- #
def collect_firewall(site, estate, expected_wans=0):
    """Gateway + WAN uplinks. Returns (status, counts, detail, reason).

    expected_wans is the operator-set number of uplinks this site should have
    carrying traffic; 0 means auto, which expects exactly the ports that are
    plugged in. A gateway reports every physical WAN port whether or not
    anything is in it, and counting empty ports parked Bessemer and Ivory Tower
    on a permanent "1 of 2 WAN uplinks down" that nobody could clear.
    """
    host = estate.host_by_name(site["gateway_host"])
    if host is None:
        return "down", {"wansUp": 0, "wansTotal": 0}, {}, \
            f"no console named {site['gateway_host']!r} on this UniFi account"
    if not is_gateway(host):
        hw = ((host.get("reportedState") or {}).get("hardware") or {}).get("shortname")
        return "down", {"wansUp": 0, "wansTotal": 0}, {}, \
            f"{Estate._name(host)} is a {hw}, not a gateway — it has no WAN uplinks"

    state = host.get("reportedState") or {}
    hardware = state.get("hardware") or {}
    online = str(state.get("state") or "").lower() == "connected"

    wans = []
    for wan in (state.get("wans") or []):
        if not wan.get("enabled", True):
            continue
        # `plugged` is the link state; a WAN with no IPv4 is up but not carrying.
        wans.append({
            "id": wan.get("type") or wan.get("interface") or f"wan{len(wans) + 1}",
            "interface": wan.get("interface") or "",
            "port": wan.get("port"),
            "up": bool(wan.get("plugged")) and bool(wan.get("ipv4")),
            "plugged": bool(wan.get("plugged")),
            "ip": wan.get("ipv4") or "",
            "mac": wan.get("mac") or "",
            "speedType": wan.get("speedType") or "",
        })
    # WAN before WAN2 before WAN3, so the primary reads first.
    wans.sort(key=lambda w: (len(w["id"]), w["id"]))

    up = [w for w in wans if w["up"]]
    plugged = [w for w in wans if w["plugged"]]
    expected = expected_wans if expected_wans > 0 else len(plugged)
    # wansTotal stays the physical enabled-port census it has always been. Every
    # numeric count here is written to the history sidecar and charted, so
    # redefining one mid-flight would splice two different quantities together
    # and show a hardware step-change that never happened. The expectation
    # ships beside it under its own name.
    #
    # wansExpected is floored at the number actually up so the card can never
    # render "3/2 WAN" when an operator sets a count below the real uplinks.
    counts = {"wansUp": len(up),
              "wansTotal": len(wans),
              "wansExpected": max(expected, len(up)),
              "wansPlugged": len(plugged),
              "wansExpectedSource": 1 if expected_wans > 0 else 0}
    detail = {
        "gateway": {
            "name": Estate._name(host) or hardware.get("name") or "Gateway",
            "model": hardware.get("name") or hardware.get("shortname") or "",
            "shortname": hardware.get("shortname") or "",
            "version": state.get("version") or "",
            "ip": host.get("ipAddress") or "",
            "state": "ONLINE" if online else str(state.get("state") or "").upper(),
        },
        "wans": wans,
        # A site with a gateway and no access points has no Wireless row, and
        # its switches would otherwise be reported nowhere.
        "devices": device_roster(estate.devices_for_host(host)),
    }

    if not online:
        return "down", counts, detail, f"gateway {Estate._name(host)} is not connected to UniFi"
    if not wans:
        return "down", counts, detail, "gateway reports no enabled WAN uplinks"
    if expected == 0:
        # Every port is empty. Nothing is configured to carry traffic, so there
        # is nothing to call down; say that rather than invent an outage.
        return "down", counts, detail, "no WAN uplink is plugged in"
    if not up:
        return "down", counts, detail, "all WAN uplinks down"
    if len(up) < expected:
        missing = ", ".join(w["id"] for w in wans if not w["up"]) or "an unplugged port"
        return "degraded", counts, detail, (
            f"{expected - len(up)} of {expected} WAN uplinks down ({missing})")
    return "healthy", counts, detail, None


def collect_wireless(site, estate, rules=None):
    """Access points + clients. Returns (status, counts, detail, reason).

    rules is fetch_wireless_rules() output: which APs are counted out of the
    site's health, and how many counted APs offline is degraded or down.
    """
    rules = rules or DEFAULT_WIRELESS_RULES
    ignored_ids = rules.get("ignored") or frozenset()
    host = estate.host_by_name(site["wireless_host"])
    if host is None:
        return "down", {"apsOnline": 0, "apsTotal": 0, "clients": 0}, {}, \
            f"no console named {site['wireless_host']!r} on this UniFi account"
    record = estate.site_for_host(host)
    if record is None:
        return "down", {"apsOnline": 0, "apsTotal": 0, "clients": 0}, {}, \
            f"{Estate._name(host)} reports no site statistics"

    stats = record.get("statistics") or {}
    c = stats.get("counts") or {}
    total = int(c.get("wifiDevice") or 0)
    offline = int(c.get("offlineWifiDevice") or 0)
    online_count = max(0, total - offline)
    tx_retry = num((stats.get("percentages") or {}).get("txRetry"))

    radios = [d for d in estate.devices_for_host(host) if is_wireless(d)]
    is_ignored = lambda d: bool(ignored_ids) and ap_id(d) in ignored_ids  # noqa: E731
    is_offline = lambda d: str(d.get("status") or "").lower() != "online"  # noqa: E731

    # The device list only names the offline APs; the counts above are truth.
    # Ignored APs are left out of the names, since they no longer move the row.
    offline_names = sorted(
        d.get("name") or d.get("model") or d.get("mac") or "?"
        for d in radios if is_offline(d) and not is_ignored(d)
    )

    # Counted = the site statistics minus what the operator counted out. The
    # statistics and the device list do not always agree (a building bridge can
    # be listed but not counted), so only ignored radios that the list shows are
    # subtracted, and the result is clamped rather than allowed to go negative.
    ignored_radios = [d for d in radios if is_ignored(d)]
    ignored_offline = sum(1 for d in ignored_radios if is_offline(d))
    counted_total = max(0, total - len(ignored_radios))
    counted_offline = min(counted_total, max(0, offline - ignored_offline))
    counted_online = counted_total - counted_offline

    aps = sorted(
        ({
            "name": d.get("name") or d.get("model") or d.get("mac") or "?",
            "mac": d.get("mac") or "",
            "ignored": is_ignored(d),
            "model": d.get("shortname") or d.get("model") or "",
            "ip": d.get("ip") or "",
            "state": str(d.get("status") or "").upper(),
            "version": d.get("version") or "",
            "firmware": d.get("firmwareStatus") or "",
            "since": d.get("startupTime") or "",
        } for d in estate.devices_for_host(host) if is_wireless(d)),
        key=lambda a: a["name"].lower(),
    )

    # Everything adopted to this console, not only the radios. is_wireless()
    # filters switches, CloudKeys, recorders, PDUs and cameras out of the AP
    # list above, but they are already in hand and a switch going dark matters,
    # so the full roster ships alongside it. Radios sort first, then by name.
    devices = device_roster(estate.devices_for_host(host), is_ignored)
    devices_offline = sum(1 for d in devices if d["state"] != "ONLINE")

    counts = {
        "apsOnline": online_count,
        "apsTotal": total,
        "devicesTotal": len(devices),
        "devicesOffline": devices_offline,
        "clients": int(c.get("wifiClient") or 0),
        "guests": int(c.get("guestClient") or 0),
        "wiredClients": int(c.get("wiredClient") or 0),
        "txRetryPct": tx_retry,
        # What the status below is judged on. apsOnline / apsTotal stay the
        # site's raw statistics, because they are charted and redefining them
        # would splice two quantities into one history line.
        "apsCountedOnline": counted_online,
        "apsCountedTotal": counted_total,
        "apsIgnored": len(ignored_radios),
    }
    detail = {
        "site": (record.get("meta") or {}).get("desc") or Estate._name(host),
        "controller": Estate._name(host),
        "aps": aps,
        "devices": devices,
        "wlan": {
            "offlineNames": offline_names,
            "totalDevices": int(c.get("totalDevice") or 0),
            "offlineDevices": int(c.get("offlineDevice") or 0),
            "pendingUpdate": int(c.get("pendingUpdateDevice") or 0),
            "ssids": int(c.get("wifiConfiguration") or 0),
        },
        "rules": {"degradedAt": rules.get("degradedAt", 1),
                  "downAt": rules.get("downAt", 0),
                  "txRetryPct": rules.get("txRetryPct", TX_RETRY_DEGRADED_PCT),
                  "ignored": sorted(ignored_ids)},
    }

    degraded_at = max(1, int(rules.get("degradedAt") or 1))
    down_at = max(0, int(rules.get("downAt") or 0))
    tx_limit = float(rules.get("txRetryPct") or 0)
    ignored_note = f", {len(ignored_radios)} ignored" if ignored_radios else ""

    if total == 0:
        return "down", counts, detail, "no access points on this site"
    if counted_total == 0:
        # Every AP is counted out. Nothing is being judged, so nothing is down.
        return "healthy", counts, detail, None
    if counted_online == 0:
        return "down", counts, detail, \
            f"every counted access point is offline{ignored_note}"
    listed = ", ".join(offline_names[:4]) or f"{counted_offline} AP(s)"
    summary = (f"{counted_offline} of {counted_total} access points offline "
               f"({listed}){ignored_note}")
    if down_at and counted_offline >= down_at:
        return "down", counts, detail, summary
    if counted_offline >= degraded_at:
        return "degraded", counts, detail, summary
    if tx_limit > 0 and tx_retry is not None and tx_retry > tx_limit:
        return "degraded", counts, detail, f"wireless tx-retry {tx_retry}% (over {tx_limit:g}%)"
    return "healthy", counts, detail, None


# --------------------------------------------------------------------------- #
COLLECTORS = {"firewall": collect_firewall, "wireless": collect_wireless}


def run_row(kind, site, estate, push_token, base, fatal=None, api_ms=0.0,
            discovery=None, expected_wans=0, wireless_rules=None):
    """Collect and push one row. Returns True if Gatus does not know this key.

    A 404 from the snapshot push is not an error to shout about once per sweep:
    it is how a console that nobody has added to config.yaml announces itself.
    The caller gathers those and prints one paste-ready block at the end.
    """
    key = f"{kind}_{site['slug']}"
    # The key is built from a console name now, not a hardcoded slug, and
    # sanitize() deliberately mirrors the Go function rather than making names
    # URL-safe. Anything it leaves behind (% and ? in particular) is structural
    # in a URL and has to be escaped here.
    safe_key = urllib.parse.quote(key, safe="")
    started = time.monotonic()
    if fatal:
        # Contract with LocationCard.vue: this prefix paints the bar BLACK
        # ("nothing reported") instead of red ("reported and failing").
        status, counts, detail, reason = "down", {}, {}, f"no unifi reporting ({fatal})"
    else:
        try:
            if kind == "firewall":
                status, counts, detail, reason = collect_firewall(
                    site, estate, expected_wans)
            else:
                status, counts, detail, reason = collect_wireless(
                    site, estate, wireless_rules)
        except (urllib.error.URLError, OSError, ValueError, KeyError) as exc:
            status, counts, detail, reason = "down", {}, {}, f"no unifi reporting ({exc})"
    # Response time = the UniFi API round-trip. One estate read serves every row,
    # so each row is charged that shared cost; the per-row work after it is pure
    # local computation and would otherwise report a meaningless 0ms.
    duration_ms = api_ms + (time.monotonic() - started) * 1000.0

    # 'degraded' is a warning, not a hard failure — only 'down' fails the check,
    # matching how the phones row behaves.
    success = status != "down"
    print(f"{key}: status={status} counts={counts} dur={int(duration_ms)}ms"
          + (f" reason={reason}" if reason else ""))

    # What discovery saw this sweep rides along on every snapshot, so the UI can
    # diff it against the keys it already holds and say "2 consoles found that
    # are not on the dashboard" without another route or another poll.
    if discovery is not None:
        detail = dict(detail)
        detail["discovery"] = discovery

    body = {"kind": kind, "status": status, "site": site["label"],
            "counts": counts, "detail": detail}
    try:
        push(f"{base}/api/v1/unifi/{safe_key}", push_token, body)
    except urllib.error.HTTPError as exc:
        # HTTPError subclasses URLError, so this has to be caught first.
        if exc.code == 404:
            return True
        print(f"WARN: snapshot push failed for {key}: {exc}", file=sys.stderr)
    except (urllib.error.URLError, OSError) as exc:
        print(f"WARN: snapshot push failed for {key}: {exc}", file=sys.stderr)
    q = {"success": "true" if success else "false", "duration": f"{int(duration_ms)}ms"}
    # Send the reason for a DEGRADED result too, not just a failure. Gatus stores
    # it against the passing result, which is how the dashboard can paint "1 of 2
    # WAN uplinks down" amber instead of green without raising a down alert.
    if reason:
        q["error"] = reason
    try:
        push(f"{base}/api/v1/endpoints/{safe_key}/external?{urllib.parse.urlencode(q)}",
             push_token)
    except urllib.error.HTTPError as exc:
        if exc.code == 404:
            return True
        print(f"WARN: result push failed for {key}: {exc}", file=sys.stderr)
    except (urllib.error.URLError, OSError) as exc:
        print(f"WARN: result push failed for {key}: {exc}", file=sys.stderr)
    return False


def sweep_once():
    api_key = (os.environ.get("UNIFI_API_KEY")
               or os.environ.get("UNIFI_DECATUR_API_KEY") or "").strip()
    push_token = (os.environ.get("UNIFI_PUSH_TOKEN")
                  or os.environ.get("PHONES_PUSH_TOKEN") or "").strip()
    base = os.environ.get("GATUS_PUSH_BASE", "http://localhost:8080")
    if not push_token:
        print("ERROR: neither UNIFI_PUSH_TOKEN nor PHONES_PUSH_TOKEN is set", file=sys.stderr)
        sys.exit(1)
    if not api_key:
        print("ERROR: UNIFI_API_KEY not set", file=sys.stderr)
        sys.exit(1)

    # One estate read serves every row. If the cloud API is unreachable, every
    # row reports "nothing reported" rather than a fake failure.
    estate, fatal = None, None
    api_started = time.monotonic()
    try:
        estate = Estate(api_key)
    except (urllib.error.URLError, OSError, ValueError) as exc:
        fatal = f"UniFi cloud API unreachable: {exc}"
        print(f"ERROR: {fatal}", file=sys.stderr)
    api_ms = (time.monotonic() - api_started) * 1000.0

    if fatal:
        # Discovery needs the API that just failed, so fall back to the rows the
        # last good sweep saw. Without this a dead cloud API leaves every row
        # showing stale data instead of going black.
        #
        # The on-disk cache is tried FIRST and the readback second: Gatus keeps
        # its UniFi snapshots in an in-process map that is wiped on restart, so
        # if both came up while the cloud API was already down the readback is
        # empty and nothing would be pushed at all.
        rows = load_site_cache() or known_rows(base)
        discovery = None
        if not rows:
            print("WARN: UniFi API is down and no cached rows are known, so no "
                  "row can be marked as not reporting this sweep", file=sys.stderr)
    else:
        try:
            sites = discover_sites(estate)
        except Exception as exc:  # one malformed console must not end the sweep
            print(f"ERROR: discovery failed, falling back to known rows: {exc}",
                  file=sys.stderr)
            sites = []
        rows = [(kind, site) for site in sites for kind in ("firewall", "wireless")
                if site.get("gateway_host" if kind == "firewall" else "wireless_host")]
        if rows:
            save_site_cache(rows)
        else:
            rows = load_site_cache() or known_rows(base)
        discovery = {
            "consoles": [{"label": site["label"], "slug": site["slug"],
                          "firewall": bool(site["gateway_host"]),
                          "wireless": bool(site["wireless_host"])}
                         for site in sites],
            "sweptAt": int(time.time()),
        }
        print(f"discovered {len(sites)} console(s), {len(rows)} row(s): "
              + ", ".join(f"{k}_{s['slug']}" for k, s in rows))

    # Read every firewall row's expected-uplink setting up front. Doing it
    # inside run_row put a localhost round-trip inside the window that the row's
    # reported latency is measured over, which made the Firewall row's chart
    # partly a measurement of Gatus's own responsiveness.
    settings = {}
    wireless_rules = {}
    for kind, site in rows:
        key = f"{kind}_{site['slug']}"
        if kind == "firewall":
            settings[key] = fetch_uplink_settings(base, key)
        elif not fatal:
            wireless_rules[key] = fetch_wireless_rules(base, key)

    unregistered = []
    for kind, site in rows:
        try:
            if run_row(kind, site, estate, push_token, base, fatal, api_ms, discovery,
                       settings.get(f"{kind}_{site['slug']}", 0),
                       wireless_rules.get(f"{kind}_{site['slug']}")):
                unregistered.append((kind, site))
        except Exception as exc:  # never let one row kill the sweep
            print(f"ERROR running {kind}_{site['slug']}: {exc}", file=sys.stderr)

    if unregistered:
        token_var = ("UNIFI_PUSH_TOKEN" if os.environ.get("UNIFI_PUSH_TOKEN")
                     else "PHONES_PUSH_TOKEN")
        print(render_unregistered_yaml(unregistered, token_var), file=sys.stderr)


def main():
    load_dotenv()
    if os.environ.get("LOOP") == "1":
        lo = int(os.environ.get("SWEEP_MIN", "30"))
        hi = int(os.environ.get("SWEEP_MAX", "60"))
        while True:
            try:
                sweep_once()
            except Exception as exc:
                # The loop IS the retry. Exiting here would take the container
                # down and stop every row, not just the one that failed.
                print(f"ERROR: sweep failed: {exc}", file=sys.stderr)
            time.sleep(random.uniform(lo, hi))
    else:
        sweep_once()


if __name__ == "__main__":
    main()
