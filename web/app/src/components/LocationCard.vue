<template>
  <!-- Hover lifts with shadow only, deliberately NOT a transform: translating
       the card by a fractional device pixel (any browser zoom does that) puts
       it on a composited layer and every label on the card goes blurry. -->
  <Card class="location h-full flex flex-col transition-[box-shadow,border-color] duration-200 ease-out hover:shadow-xl dark:hover:border-gray-700">
    <CardHeader class="px-3 sm:px-5 pt-3 sm:pt-4 pb-2 space-y-0">
      <div class="flex items-start justify-between gap-2">
        <CardTitle class="text-base sm:text-lg truncate">
          <span :data-tooltip="title" class="block truncate">{{ title }}</span>
        </CardTitle>
        <div class="flex-shrink-0 flex items-center gap-1">
          <CardSettingsMenu :name="name" :rows="settingsRows" />
          <span v-if="isSimulated" class="text-[9px] font-bold uppercase tracking-wide px-1 py-0.5 rounded bg-amber-500 text-white" data-tooltip="Simulated (not real)">SIM</span>
          <StatusBadge :status="currentStatus" />
        </div>
      </div>
    </CardHeader>

    <CardContent class="loc-content flex-1 pb-3 sm:pb-4 px-3 sm:px-5 pt-1">
      <!-- loc-dense: five or more rows tightens the GAP only. Bar height is
           uniform across every card on the wall (see --loc-bar-h), because a
           two-row site and a seven-row site sitting side by side with different
           sized bars is what made the grid read as broken. -->
      <div ref="rowsEl" class="loc-rows" :class="{ 'loc-dense': displayRows.length > 4 }">
        <div v-for="(row, rowIdx) in displayRows" :key="row.key" class="loc-row flex items-center gap-2"
          :class="{ 'opacity-50': row.paused, 'is-overall': row.isOverall, 'has-meta': hasMeta(row) }">
          <!-- Row label -->
          <div class="loc-rowlabel w-16 sm:w-[68px] shrink-0">
            <component
              :is="row.to ? 'a' : 'span'"
              :href="row.to"
              @click="row.to && navigate($event, row.to)"
              :data-tooltip="row.tooltip"
              :class="[
                'block truncate text-[11px] sm:text-xs font-medium',
                row.isOverall
                  ? (row.to ? 'text-foreground hover:text-primary cursor-pointer' : 'text-foreground')
                  : row.to ? 'text-muted-foreground hover:text-primary cursor-pointer'
                  : row.segmented ? 'text-muted-foreground'
                  : 'text-muted-foreground/40'
              ]"
            >
              {{ row.label }}
            </component>
            <!-- ISP + IP (shown only in fullscreen) -->
            <div v-if="hasMeta(row)" class="loc-meta leading-tight mt-0.5">
              <div v-if="row.isp" class="truncate text-[11px] text-muted-foreground">{{ row.isp }}</div>
              <div v-if="row.ip" class="loc-ip truncate text-[11px] font-mono text-muted-foreground/70">{{ row.ip }}</div>
            </div>
          </div>

          <!-- Status bars -->
          <div class="loc-bars flex-1 flex">
            <template v-for="{ cell, idx: cellIdx } in visibleCells(row)" :key="cellIdx">
              <!-- Sliced bar: one segment per underlying endpoint, stacked
                   inside the SAME bar footprint, so the row keeps the height
                   and rhythm of every other row while still saying which of
                   the three is the one that went away. -->
              <div
                v-if="row.segmented"
                class="ping-cell bar-appear loc-slices flex-1 loc-pill overflow-hidden flex flex-col"
                :style="{ '--i': cellIdx }"
              >
                <div
                  v-for="(seg, segIdx) in cell.segments"
                  :key="segIdx"
                  :class="sliceClass(effectiveToken(seg.token, rowIdx, cellIdx * 4 + segIdx), `${rowIdx}:${cellIdx}:${segIdx}` === selectedKey)"
                  :data-tooltip="seg.label"
                  @mouseenter="seg.result && handleMouseEnter(seg.result, $event)"
                  @mouseleave="seg.result && handleMouseLeave($event)"
                  @click.stop="seg.result && handleClick(seg.result, $event, rowIdx, `${cellIdx}:${segIdx}`)"
                />
              </div>
              <div
                v-else
                :class="[cellClass(effectiveToken(cell.token, rowIdx, cellIdx), `${rowIdx}:${cellIdx}` === selectedKey), 'ping-cell bar-appear']"
                :style="{ '--i': cellIdx }"
                @mouseenter="cell.result && handleMouseEnter(cell.result, $event)"
                @mouseleave="cell.result && handleMouseLeave($event)"
                @click.stop="cell.result && handleClick(cell.result, $event, rowIdx, cellIdx)"
              />
            </template>
          </div>

          <!-- Trailing metric: latency on the link rows, live counts on the
               UniFi rows, best-of latency on Overall. Same reserved width on
               every row so all the bar sets stay perfectly aligned. -->
          <div
            class="loc-rowvalue w-[62px] sm:w-[70px] shrink-0 text-right overflow-hidden"
            :data-tooltip="row.isOverall ? 'Current best latency across WANs' : null"
          >
            <div
              :class="[
                'truncate text-[10px] sm:text-[11px] tabular-nums leading-tight',
                row.valueBad ? 'text-destructive font-medium' : 'text-muted-foreground'
              ]"
            >{{ row.value }}</div>
            <div v-if="row.valueSub" class="loc-meta truncate text-[10px] text-muted-foreground/70 tabular-nums leading-tight">
              {{ row.valueSub }}
            </div>
          </div>
        </div>
      </div>

      <!-- Data-age label (updates live) -->
      <div class="loc-age text-[11px] text-muted-foreground mt-2 pl-[72px] sm:pl-[76px]">
        <span>{{ oldestResultTime }}</span>
      </div>
    </CardContent>
  </Card>
</template>

<script setup>
import { computed, ref, watch, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { Card, CardHeader, CardTitle, CardContent } from '@/components/ui/card'
import StatusBadge from '@/components/StatusBadge.vue'
import { generatePrettyTimeAgo } from '@/utils/time'
import CardSettingsMenu from '@/components/CardSettingsMenu.vue'
import { now, simulations, unifiSnapshots, isMonitored, cardTitleFor, rowLabelFor, isRowHidden, rowOrder } from '@/store'
// Share names for the SMB rows. The endpoint GROUP has to stay a bare
// drive letter, because it becomes part of the /endpoints/{key} URL and
// config/key/key.go does not strip backslashes or spaces. The LABEL has no
// such constraint, so the row can read "L: Company Hub" while the key
// stays "l:_smb-shares".
import { isSmbShareKey, shareFor, uncPath } from '@/utils/smbShares'

const router = useRouter()

const props = defineProps({
  name: { type: String, required: true },
  endpoints: { type: Array, default: () => [] },
  maxResults: { type: Number, default: 50 },
})

const emit = defineEmits(['showTooltip', 'rowcount'])

// Latency thresholds (ms) for the Overall Health row.
// The Overall row colours its bars by latency, and a fixed millisecond
// threshold cannot work across the kinds of row this dashboard now carries.
// A WAN ping is 20 to 40 ms. An SMB share mount is connect, authenticate, open
// the share and list its root across a VPN, which is legitimately 280 ms. A
// hypervisor sweep is a TCP probe plus a WinRM session and runs into seconds.
// With the old fixed 100 / 250 ms the SMB card sat solid red forever while
// every share was perfectly healthy.
//
// So the thresholds are derived from the card's OWN recorded history: the
// median of its successful checks is "normal here", and a bar is amber or red
// only when it is a multiple of that. The absolute floors keep the old
// behaviour for fast rows, where a 3x jump is still only 90 ms and nobody
// cares: nothing under FLOOR_AMBER is ever painted as a problem.
const BASELINE_AMBER_FACTOR = 1.6
const BASELINE_RED_FACTOR = 3
const FLOOR_AMBER_MS = 120
const FLOOR_RED_MS = 250
// Below this many successful samples there is no baseline worth trusting, and
// inventing one from two data points is how a healthy card turns red on a cold
// start. Until then a pass is simply green.
const MIN_BASELINE_SAMPLES = 8
// How far back the baseline looks. Long enough to be stable, short enough
// that a row which changes what it measures re-baselines within the hour.
const RECENT_SAMPLES = 20

const selectedKey = ref(null)

// --- Classify endpoints into the card's rows by their group ---
const classify = (group) => {
  const g = (group || '').toLowerCase()
  if (/wan\s*1|primary/.test(g)) return 'wan1'
  if (/wan\s*2|backup|secondary/.test(g)) return 'wan2'
  if (/firewall|gateway|edge/.test(g)) return 'firewall'
  if (/wireless|wi-?fi|wlan|access\s*point/.test(g)) return 'wireless'
  if (/phone|voip|sip/.test(g)) return 'phones'
  // DNS groups are collected rather than slotted: several of them collapse into
  // one row (see pushSegmentedRow), so the group carries which resolver it is —
  // "DNS MS-DC01" — and the prefix is stripped off for the segment label.
  if (/^dns\b/.test(g)) return 'dns'
  return 'other'
}

// "DNS MS-DC01" -> "MS-DC01". What is left identifies the slice.
const segmentLabel = (group) => (group || '').replace(/^dns[\s:_-]*/i, '').trim() || 'DNS'

// ISP name is the text in parentheses of the group, e.g. "WAN 1 (Comcast Fiber)".
const ispFromGroup = (group) => {
  const m = (group || '').match(/\(([^)]+)\)/)
  return m ? m[1].trim() : ''
}

// IP is the ping/target host from the most recent result.
const ipOf = (endpoint) => {
  if (!endpoint || !endpoint.results || endpoint.results.length === 0) return ''
  const r = endpoint.results[endpoint.results.length - 1]
  return r && r.hostname ? r.hostname : ''
}

const shortLabel = (group) => {
  switch (classify(group)) {
    case 'wan1': return 'WAN 1'
    case 'wan2': return 'WAN 2'
    case 'firewall': return 'Firewall'
    case 'wireless': return 'Wireless'
    case 'phones': return 'Phones'
    default: return group || '—'
  }
}

// "L:" on its own says nothing about which share it is. The label gets the
// share name too; the full UNC path goes in the row tooltip and on the
// drill-in. Falls back to the bare group if the catalog has no entry.
const rowLabelForEndpoint = (endpoint) => {
  if (endpoint && isSmbShareKey(endpoint.key)) {
    const share = shareFor(endpoint.key)
    if (share) return `${share.drive} ${share.share}`
  }
  return shortLabel(endpoint && endpoint.group)
}

const smbTooltip = (endpoint) => {
  if (!endpoint || !isSmbShareKey(endpoint.key)) return ''
  const share = shareFor(endpoint.key)
  return share ? uncPath(share) : ''
}

const slots = computed(() => {
  const s = { wan1: null, wan2: null, firewall: null, wireless: null, phones: null, dns: [], others: [] }
  for (const ep of props.endpoints) {
    const c = classify(ep.group)
    if (c === 'other') s.others.push(ep)
    else if (c === 'dns') s.dns.push(ep)
    else if (!s[c]) s[c] = ep
    else s.others.push(ep)
  }
  return s
})

const hasWanLayout = computed(() =>
  !!(slots.value.wan1 || slots.value.wan2 || slots.value.firewall || slots.value.wireless || slots.value.phones))

// Pad an endpoint's results to maxResults (nulls at the front), like EndpointCard.
const padResults = (endpoint) => {
  const results = [...(endpoint?.results || [])]
  while (results.length < props.maxResults) results.unshift(null)
  return results.slice(-props.maxResults)
}

// "Nothing reported" is a distinct failure from "reported and failing": a site
// with 0 phones registered, or a UniFi console we can't read, has no health
// signal at all, and painting that red makes it look like an outage. Both
// collectors flag it with a fixed error prefix — "no phones reporting" and
// "no unifi reporting" — and it renders BLACK. Keep this in step with the
// prefixes in collector/phone_collector.py, collector/unifi_collector.py
// and collector/smb_collector.py.
const NOT_REPORTING = /^no (phones|unifi|smb) reporting\b/i
const isNotReporting = (result) =>
  !!result && !result.success && (result.errors || []).some((e) => NOT_REPORTING.test(e))

// A collector that reports three states (healthy / degraded / down) pushes
// degraded as a PASS carrying its reason, so a partial problem doesn't fire a
// down alert. A successful result with errors therefore means "passed, with a
// warning" — 1 of 2 WAN uplinks down, 4 of 23 APs offline — and reads AMBER.
// Painting it green would hide exactly the problems this dashboard exists for.
const isWarning = (result) => !!result && result.success && (result.errors || []).length > 0

const endpointRowCells = (endpoint) => {
  const padded = padResults(endpoint)
  return padded.map((result) => {
    if (!result) return { token: 'none', result: null }
    if (result.success) return { token: isWarning(result) ? 'amber' : 'green', result }
    return { token: isNotReporting(result) ? 'nodata' : 'red', result }
  })
}

// Paused endpoints are excluded from the site's rollup: the Overall row and the
// header badge. Their own row still renders (muted) so you can see it is paused
// rather than wondering where it went.
const activeEndpoints = computed(() => props.endpoints.filter((ep) => isMonitored(ep.key)))

// What "normal" costs for each ROW, in milliseconds.
//
// Per row, not per card: one card can hold rows that measure different work.
// The Hypervisors card has a host whose full inventory legitimately takes 20
// seconds sitting next to one that is refused in 300 ms, and a single card-wide
// number would call one of them broken whichever way it landed.
//
// Median of a RECENT window, not of all history. These rows change what they
// measure: the SMB rows were a 30 ms port check this morning and are now a 280
// ms share mount, and a baseline over all history stays anchored to the old
// era and paints the new one red. A recent window ages that out on its own.
//
// Median rather than mean so one slow outlier does not lift the bar and hide
// the next one.
const baselineFor = (results) => {
  const samples = []
  for (let i = results.length - 1; i >= 0 && samples.length < RECENT_SAMPLES; i--) {
    const r = results[i]
    if (r && r.success && r.duration) samples.push(r.duration / 1000000)
  }
  if (samples.length < MIN_BASELINE_SAMPLES) return null
  samples.sort((a, b) => a - b)
  const mid = Math.floor(samples.length / 2)
  return samples.length % 2 ? samples[mid] : (samples[mid - 1] + samples[mid]) / 2
}

const baselines = computed(() => {
  const map = {}
  for (const ep of activeEndpoints.value) map[ep.key] = baselineFor(ep.results || [])
  return map
})

const latencyToken = (key, ms) => {
  const baseline = baselines.value[key]
  // No baseline yet: a check that passed is green. Do not guess from two points.
  if (baseline === null || baseline === undefined) return 'green'
  const amberAt = Math.max(baseline * BASELINE_AMBER_FACTOR, FLOOR_AMBER_MS)
  const redAt = Math.max(baseline * BASELINE_RED_FACTOR, FLOOR_RED_MS)
  if (ms <= amberAt) return 'green'
  if (ms <= redAt) return 'amber'
  return 'red'
}

const TOKEN_RANK = { green: 0, amber: 1, red: 2 }

// Overall Health row: best (lowest) latency across the location's WANs per slice.
const overallCells = computed(() => {
  // Carry the key alongside each padded series: every result is judged against
  // its OWN row's baseline, so a slow-by-nature row cannot drag the card red.
  const padded = activeEndpoints.value.map((ep) => ({ key: ep.key, results: padResults(ep) }))
  const cells = []
  for (let i = 0; i < props.maxResults; i++) {
    const slice = padded
      .map((p) => ({ key: p.key, result: p.results[i] }))
      .filter((x) => x.result)
    if (slice.length === 0) {
      cells.push({ token: 'none', result: null })
      continue
    }
    const up = slice.filter((x) => x.result.success && x.result.duration)
    if (up.length === 0) {
      // Everything in this slice failed, but if the ONLY thing that failed was
      // a not-reporting feed, there is no outage to call red.
      const token = slice.every((x) => isNotReporting(x.result)) ? 'nodata' : 'red'
      cells.push({ token, result: slice[0].result })
      continue
    }
    // Best row wins the slice: healthiest token first, lowest latency to break
    // a tie. That keeps the old "best of the WANs" behaviour on a link card.
    let bestToken = null
    let bestResult = null
    for (const x of up) {
      const token = latencyToken(x.key, x.result.duration / 1000000)
      if (bestToken === null
          || TOKEN_RANK[token] < TOKEN_RANK[bestToken]
          || (TOKEN_RANK[token] === TOKEN_RANK[bestToken] && x.result.duration < bestResult.duration)) {
        bestToken = token
        bestResult = x.result
      }
    }
    cells.push({ token: bestToken, result: bestResult })
  }
  return cells
})

const currentLatencyLabel = computed(() => {
  for (let i = overallCells.value.length - 1; i >= 0; i--) {
    const c = overallCells.value[i]
    if (c.result && c.result.duration) {
      return `~${Math.round(c.result.duration / 1000000)}ms`
    }
  }
  return 'N/A'
})

// --- Trailing metrics -----------------------------------------------------
// Every row carries a value at its right edge, not just Overall. The column was
// already reserved on Overall, so filling it on the rows above costs no layout
// and turns dead width into the numbers you'd otherwise have to drill in for.
const latestResult = (endpoint) => {
  const r = endpoint && endpoint.results
  return r && r.length ? r[r.length - 1] : null
}

// Latency of the most recent check, or "down" when that check failed.
const latencyOf = (endpoint) => {
  const r = latestResult(endpoint)
  if (!r) return { value: '', bad: false }
  if (!r.success) return { value: 'down', bad: true }
  return { value: r.duration ? `${Math.round(r.duration / 1000000)}ms` : '', bad: false }
}

// Firewall / Wireless read from the UniFi side channel, which carries counts an
// external-endpoint's pass/fail cannot. Falls back to latency until the
// collector has reported.
const unifiCounts = (endpoint) => {
  const snap = endpoint ? unifiSnapshots.value[endpoint.key] : null
  return snap && snap.counts ? snap.counts : null
}
const unifiDetail = (endpoint) => {
  const snap = endpoint ? unifiSnapshots.value[endpoint.key] : null
  return snap && snap.detail ? snap.detail : null
}

const firewallMetric = (endpoint) => {
  const c = unifiCounts(endpoint)
  if (!c || c.wansTotal == null) return latencyOf(endpoint)
  // The primary uplink's link type is the one extra fact worth the fullscreen
  // sub-line: it tells you whether the site is on fibre or a coax backup.
  const wans = (unifiDetail(endpoint) || {}).wans || []
  const primary = wans[0] || {}
  // wansTotal is the physical enabled-port census; the row is judged against
  // what the site is EXPECTED to have carrying traffic. Older snapshots have no
  // wansExpected, so fall back to the census and behave as before.
  const expected = c.wansExpected != null ? c.wansExpected : c.wansTotal
  // In auto mode the expectation is "whatever is plugged in", which cannot tell
  // a never-used port from one whose link just dropped. Say so in the tooltip
  // rather than letting a quietly de-linked WAN read as a clean full house.
  const auto = c.wansExpectedSource === 0
  const idle = c.wansPlugged != null ? c.wansTotal - c.wansPlugged : 0
  return {
    value: `${c.wansUp}/${expected} WAN`,
    bad: c.wansUp < expected,
    sub: primary.speedType || '',
    tooltip: `${c.wansUp} of ${expected} WAN uplinks up`
      + (primary.ip ? ` · ${primary.ip}` : '')
      + (auto && idle > 0
        ? ` · expected count is automatic, and ${idle} unplugged port`
          + `${idle === 1 ? ' is' : 's are'} not counted`
        : '')
      + (auto ? '' : ' · expected count set manually'),
  }
}
const wirelessMetric = (endpoint) => {
  const c = unifiCounts(endpoint)
  if (!c || c.apsTotal == null) return latencyOf(endpoint)
  // Lead with the COUNTED pair (APs an operator counted out are left out),
  // since that is what the row's status is judged on. Older snapshots lack it.
  const counted = c.apsCountedTotal != null
  const online = counted ? c.apsCountedOnline : c.apsOnline
  const total = counted ? c.apsCountedTotal : c.apsTotal
  const ignored = counted ? (c.apsIgnored || 0) : 0
  return {
    value: `${online}/${total} AP`,
    bad: online < total,
    sub: c.clients != null ? `${c.clients} cl` : '',
    tooltip: `${online} of ${total} access points online`
      + (ignored ? ` · ${ignored} not counted` : '')
      + (c.clients != null ? ` · ${c.clients} clients` : ''),
  }
}

// A row backed by several endpoints reports a tally instead of a latency, and
// names the offenders on the fullscreen sub-line — a 10px slice is enough to
// tell you something is wrong from across the room, but not which one.
const segmentedMetric = (endpoints) => {
  const reported = endpoints
    .map((ep) => ({ ep, r: latestResult(ep) }))
    .filter((x) => x.r)
  if (!reported.length) return { value: '', bad: false, tooltip: 'No data yet' }
  const down = reported.filter((x) => !x.r.success).map((x) => segmentLabel(x.ep.group))
  const up = reported.length - down.length
  return {
    value: `${up}/${endpoints.length}`,
    bad: down.length > 0,
    sub: down.join(' '),
    tooltip: down.length
      ? `Not resolving: ${down.join(', ')}`
      : `All ${endpoints.length} resolvers answering`,
  }
}

// Transpose several endpoints' padded results into one cell per time slice,
// each carrying a segment per endpoint. Same time axis as every other row, so
// slice N here lines up with slice N above it.
const segmentedRowCells = (endpoints) => {
  const perEndpoint = endpoints.map(endpointRowCells)
  const cells = []
  for (let i = 0; i < props.maxResults; i++) {
    cells.push({
      segments: perEndpoint.map((cellsForEp, si) => ({
        ...cellsForEp[i],
        label: segmentLabel(endpoints[si].group),
      })),
    })
  }
  return cells
}

const metricFor = (kind, endpoint) => {
  if (!endpoint) return { value: '', bad: false }
  if (kind === 'firewall') return firewallMetric(endpoint)
  if (kind === 'wireless') return wirelessMetric(endpoint)
  return latencyOf(endpoint)
}

const allRows = computed(() => {
  const rows = []
  const s = slots.value

  // A row with no endpoint behind it is not drawn at all. An empty lane of grey
  // bars reads as an outage rather than as an absence, and a site with one
  // circuit and no phone system should simply show fewer rows than one with
  // both. Every row the card draws therefore has something to report.
  const pushEndpointRow = (derivedLabel, endpoint, keyName) => {
    if (!endpoint) return
    const metric = metricFor(keyName, endpoint)
    const paused = !isMonitored(endpoint.key)
    const label = rowLabelFor(props.name, keyName, derivedLabel)
    rows.push({
      key: keyName,
      label,
      endpointKey: endpoint.key,
      to: `/endpoints/${endpoint.key}`,
      tooltip: paused
        ? `${label}: monitoring paused`
        : smbTooltip(endpoint) || metric.tooltip || endpoint.group || endpoint.name,
      // The meta line under a row: ISP for a WAN, the share path for SMB.
      isp: smbTooltip(endpoint) || ispFromGroup(endpoint.group),
      ip: ipOf(endpoint),
      cells: endpointRowCells(endpoint),
      isOverall: false,
      paused,
      // A paused row shows why it is quiet instead of a number nobody is watching.
      value: paused ? 'paused' : metric.value,
      valueBad: paused ? false : metric.bad,
      valueSub: paused ? '' : (metric.sub || ''),
    })
  }

  // One row, several endpoints, bars cut into a slice each.
  const pushSegmentedRow = (derivedLabel, endpoints, keyName) => {
    const label = rowLabelFor(props.name, keyName, derivedLabel)
    const metric = segmentedMetric(endpoints)
    // Only "paused" once every slice is paused — otherwise the row is still
    // reporting something and dimming the whole thing would hide it.
    const paused = endpoints.every((ep) => !isMonitored(ep.key))
    rows.push({
      key: keyName,
      label,
      segmented: true,
      // No single endpoint to drill into, so the label isn't a link and the
      // settings menu gets one switch per slice instead of one for the row.
      endpointKey: null,
      to: null,
      segmentRows: endpoints.map((ep) => ({
        key: `${keyName}-${ep.key}`,
        label: `${label} · ${segmentLabel(ep.group)}`,
        endpointKey: ep.key,
      })),
      tooltip: paused ? `${label}: monitoring paused` : metric.tooltip,
      isp: '',
      ip: '',
      cells: segmentedRowCells(endpoints),
      isOverall: false,
      paused,
      value: paused ? 'paused' : metric.value,
      valueBad: paused ? false : metric.bad,
      valueSub: paused ? '' : (metric.sub || ''),
    })
  }

  if (hasWanLayout.value) {
    // Each of these draws only where the site actually has one: a single-circuit
    // rooftop gets no WAN 2 lane, a site with no PBX gets no Phones lane, and
    // Firewall and Wireless appear only where a UniFi console is wired up.
    pushEndpointRow('WAN 1', s.wan1, 'wan1')
    pushEndpointRow('WAN 2', s.wan2, 'wan2')
    pushEndpointRow('Firewall', s.firewall, 'firewall')
    pushEndpointRow('Wireless', s.wireless, 'wireless')
    pushEndpointRow('Phones', s.phones, 'phones')
    s.others.forEach((ep) => pushEndpointRow(rowLabelForEndpoint(ep), ep, `ep:${ep.key}`))
  } else {
    // No WAN layout (e.g. a standalone monitor) — one row per endpoint. The
    // fall-back to props.endpoints is only for a card with nothing classified
    // at all; DNS endpoints have their own row below and must not double up.
    const list = (s.others.length || s.dns.length) ? s.others : props.endpoints
    list.forEach((ep) => pushEndpointRow(rowLabelForEndpoint(ep) || ep.name, ep, `ep:${ep.key}`))
  }

  if (s.dns.length) pushSegmentedRow('DNS', s.dns, 'dns')

  // Ordered by the shared layout. Sort is stable, so rows nobody has arranged
  // keep the order above and sit after the arranged ones.
  rows.sort((a, b) => rowOrder(props.name, a.key) - rowOrder(props.name, b.key))

  rows.push({
    key: 'overall',
    label: 'Overall',
    endpointKey: null,
    // Overall drills into the whole-site view rather than any one endpoint.
    to: `/sites/${encodeURIComponent(props.name)}`,
    tooltip: `Open the ${props.name} site overview`,
    cells: overallCells.value,
    isOverall: true,
    value: currentLatencyLabel.value,
    valueBad: false,
    valueSub: '',
  })

  return rows
})

// Overall is never hidden: it is the card's rollup and its only drill-in to the
// site view, and a card with every row hidden still has to say something.
const displayRows = computed(() =>
  allRows.value.filter((row) => row.isOverall || !isRowHidden(props.name, row.key))
)

const title = computed(() => cardTitleFor(props.name))

// A row with an ISP / IP line under its label (shown on the wall) stacks three
// lines of text in its label column, which does not fit in one row's height:
// the IP line was being cut in half. Such a row gets META_ROW_WEIGHT row
// heights (index.css .loc-row.has-meta) and is counted as that much here, so
// the card sizes everything else around it instead of clipping it.
const META_ROW_WEIGHT = 1.3
const hasMeta = (row) => !row.isOverall && !!(row.isp || row.ip)

// The dashboard sizes every card's rows from this count, so it has to know how
// much height this card's rows need, in row units.
watch(
  () => displayRows.value.reduce((n, row) => n + (hasMeta(row) ? META_ROW_WEIGHT : 1), 0),
  (units) => emit('rowcount', { name: props.name, count: Math.round(units * 10) / 10 }),
  { immediate: true }
)

// Rows the card's settings menu can act on, in the order they appear. Overall is
// a rollup of the others, not a monitor of its own, so it isn't switchable.
// One entry per ROW, so the menu matches what the card draws. A sliced row is
// several endpoints behind one switch rather than several switches, which is
// what stops DNS from being one row here and three over there.
//
// Built from allRows, not displayRows: a hidden row has to stay in the menu or
// there is no way to bring it back.
const settingsRows = computed(() =>
  allRows.value
    .filter((row) => !row.isOverall)
    .map((row) => ({
      key: row.key,
      label: row.label,
      hidden: isRowHidden(props.name, row.key),
      ...(row.segmentRows
        ? { endpointKeys: row.segmentRows.map((seg) => seg.endpointKey).filter(Boolean) }
        : { endpointKey: row.endpointKey }),
    }))
)

// --- Current status for the badge (a simulation overrides the real status) ---
const isSimulated = computed(() => !!simulations[props.name])
const currentStatus = computed(() => {
  if (simulations[props.name]) return simulations[props.name]
  const latest = activeEndpoints.value
    .map((ep) => (ep.results && ep.results.length ? ep.results[ep.results.length - 1] : null))
    .filter(Boolean)
  if (latest.length === 0) return 'unknown'
  const upCount = latest.filter((r) => r.success).length
  if (upCount === 0) return 'unhealthy'
  if (upCount < latest.length) return 'degraded'
  // Everything passed, but a pass carrying a reason is a warning (see isWarning),
  // and the badge has to say so or the card claims healthy while a row is amber.
  if (latest.some(isWarning)) return 'degraded'
  return 'healthy'
})

// --- Shared time axis (based on the endpoint with the most results) ---
const primaryEndpoint = computed(() => {
  return props.endpoints.reduce((best, ep) => {
    const n = ep.results ? ep.results.length : 0
    return n > (best?.results?.length || 0) ? ep : best
  }, null)
})

const oldestResultTime = computed(() => {
  const ep = primaryEndpoint.value
  if (!ep || !ep.results || ep.results.length === 0) return ''
  const idx = Math.max(0, ep.results.length - props.maxResults)
  return generatePrettyTimeAgo(ep.results[idx].timestamp, now.value)
})

// Stable pseudo-random 0..1 so the simulated pattern doesn't flicker on re-render.
const hash01 = (n) => {
  const x = Math.sin(n * 12.9898) * 43758.5453
  return x - Math.floor(x)
}

// When a location is simulated, recolor a REALISTIC fraction of its bars — like
// a flapping/degraded connection — not every bar the same colour. Empty slots
// stay grey. Recent bars (right side) skew worse for a "down" site.
const effectiveToken = (token, rowIdx, cellIdx) => {
  if (!isSimulated.value || token === 'none' || token === 'nodata') return token
  const status = simulations[props.name]
  if (status === 'healthy') return 'green'
  const n = props.maxResults || 20
  const r = hash01(props.name.length * 7 + rowIdx * 131 + cellIdx * 17 + 1)
  if (status === 'unhealthy') {
    // Mostly red over the recent ~2/3, with occasional drops earlier.
    const recent = cellIdx >= n * 0.35
    return r < (recent ? 0.82 : 0.2) ? 'red' : 'green'
  }
  // Degraded — flapping mix of green / amber / red.
  if (r < 0.15) return 'red'
  if (r < 0.45) return 'amber'
  return 'green'
}

// --- Cell styling ---
// Slices share the colour vocabulary but not the geometry: the parent bar owns
// the height and the rounded corners, each slice just takes an equal share of
// it. The hairline border-bottom is the "cut" — it reads as one bar divided,
// not as three bars that happen to touch.
const sliceClass = (token, selected) =>
  cellClass(token, selected, 'flex-1 min-h-0 transition-all loc-slice')

const cellClass = (token, selected, base = 'flex-1 loc-pill transition-all') => {
  if (token === 'none') return `${base} bg-gray-200 dark:bg-gray-700`
  const cursor = ' cursor-pointer'
  const sel = selected ? ' sel' : ''
  switch (token) {
    case 'green': return `${base}${cursor} stbar-up${sel}`
    case 'red': return `${base}${cursor} stbar-down${sel}`
    case 'amber': return `${base}${cursor} stbar-degraded${sel}`
    case 'nodata': return `${base}${cursor} stbar-nodata${sel}`
    default: return `${base} bg-gray-200 dark:bg-gray-700`
  }
}

// --- How many pills fit ---------------------------------------------------
// A fixed number of bars is what made this look wrong: the same 20 cells were
// stretched across a 103px row in a dense grid (3px slivers) and a 572px row in
// list view (27px blocks). The COUNT follows the width instead, so the pill
// itself is one size everywhere and the row always fills edge to edge. Wider
// cards simply show more history, which is the useful direction to spend space.
const rowsEl = ref(null)
const barSlots = ref(20)
let barObserver = null

const measureBars = () => {
  const host = rowsEl.value
  if (!host) return
  const bars = host.querySelector('.loc-bars')
  if (!bars) return
  const width = bars.getBoundingClientRect().width
  if (!width) return
  // Pill geometry lives in CSS; read it back rather than duplicating the
  // numbers here, so the two cannot drift apart.
  const styles = getComputedStyle(bars)
  const pill = parseFloat(styles.getPropertyValue('--pill-w')) || 10
  const gap = parseFloat(styles.columnGap || styles.gap) || 3
  const pitch = pill + gap
  const fits = Math.floor((width + gap) / pitch)
  // Never fewer than 6: below that the row stops reading as a timeline at all.
  barSlots.value = Math.max(6, Math.min(props.maxResults, fits))
}

// Cells carry their absolute index so narrowing the window does not renumber
// them underneath a selected bar or the simulation's deterministic tokens.
const visibleCells = (row) => {
  const cells = row.cells || []
  const start = Math.max(0, cells.length - barSlots.value)
  return cells.slice(start).map((cell, i) => ({ cell, idx: start + i }))
}

onMounted(() => {
  measureBars()
  if (typeof ResizeObserver !== 'undefined' && rowsEl.value) {
    barObserver = new ResizeObserver(measureBars)
    barObserver.observe(rowsEl.value)
  }
})
onUnmounted(() => {
  barObserver?.disconnect()
  barObserver = null
})

// --- Interaction (reuses the app-wide rich tooltip) ---
const navigate = (event, path) => {
  event.preventDefault()
  router.push(path)
}

const handleMouseEnter = (result, event) => emit('showTooltip', result, event, 'hover')
const handleMouseLeave = (event) => emit('showTooltip', null, event, 'hover')

const handleClick = (result, event, rowIdx, cellIdx) => {
  window.dispatchEvent(new CustomEvent('clear-data-point-selection'))
  const key = `${rowIdx}:${cellIdx}`
  if (selectedKey.value === key) {
    selectedKey.value = null
    emit('showTooltip', null, event, 'click')
  } else {
    selectedKey.value = key
    emit('showTooltip', result, event, 'click')
  }
}

const handleClearSelection = () => { selectedKey.value = null }

onMounted(() => window.addEventListener('clear-data-point-selection', handleClearSelection))
onUnmounted(() => window.removeEventListener('clear-data-point-selection', handleClearSelection))
</script>
