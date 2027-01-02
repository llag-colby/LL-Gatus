package main

import (
	"encoding/json"
	"log"
	"net/netip"
	"os"
	"regexp"
	"strings"
)

// Which store is a computer in? SentinelOne has one site for the whole estate,
// so it cannot say. Two facts answer it without anyone typing a list:
//
//  1. A machine's public address. It leaves through its store's internet link,
//     and the address of every link is already monitored.
//  2. Its name. Once enough machines whose address gave them away share a name
//     prefix ("LLMS-..."), the prefix itself is the answer for the rest:
//     laptops at home, or a store behind another store's connection.
//
// sites.json can state prefixes outright, and those win.

// minSharedBits is how close a public address has to be to a monitored one.
// Carriers hand out small blocks, so the address being pinged is often the
// next one along from the address machines go out on. 26 bits is a run of 64.
const minSharedBits = 26

const (
	learnAtLeast = 3    // machines needed before a prefix is believed
	learnShare   = 0.80 // and how many of them must agree
)

type siteAddress struct {
	slug string
	addr netip.Addr
}

func siteByAddress(ip string, known []siteAddress) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	best, bits, tie := "", minSharedBits-1, false
	for _, k := range known {
		n := sharedBits(addr, k.addr)
		switch {
		case n > bits:
			best, bits, tie = k.slug, n, false
		case n == bits && best != "" && k.slug != best:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}

func sharedBits(a, b netip.Addr) int {
	if !a.Is4() || !b.Is4() {
		if a == b {
			return 128
		}
		return 0
	}
	x, y := a.As4(), b.As4()
	n := 0
	for i := range x {
		diff := x[i] ^ y[i]
		if diff == 0 {
			n += 8
			continue
		}
		for diff&0x80 == 0 {
			n++
			diff <<= 1
		}
		break
	}
	return n
}

// namePrefix is the leading letters of a computer name: "LLMS-SVC-WKS13" is
// "LLMS". Names with fewer than two leading letters have none.
func namePrefix(name string) string {
	name = strings.ToUpper(strings.TrimSpace(name))
	end := 0
	for end < len(name) && name[end] >= 'A' && name[end] <= 'Z' {
		end++
	}
	if end < 2 {
		return ""
	}
	return name[:end]
}

// assignSites fills in Machine.Site. fixed maps name prefixes to site slugs.
func assignSites(machines []Machine, known []siteAddress, fixed map[string]string) {
	votes := map[string]map[string]int{}
	for i := range machines {
		m := &machines[i]
		m.Site = fixed[namePrefix(m.Name)]
		if m.Site != "" {
			continue
		}
		m.Site = siteByAddress(m.ExternalIP, known)
		if p := namePrefix(m.Name); p != "" && m.Site != "" {
			if votes[p] == nil {
				votes[p] = map[string]int{}
			}
			votes[p][m.Site]++
		}
	}
	learned := map[string]string{}
	for prefix, bySite := range votes {
		total, top, site := 0, 0, ""
		for slug, n := range bySite {
			total += n
			if n > top {
				top, site = n, slug
			}
		}
		if total >= learnAtLeast && float64(top) >= learnShare*float64(total) {
			learned[prefix] = site
		}
	}
	for i := range machines {
		if machines[i].Site == "" {
			machines[i].Site = learned[namePrefix(machines[i].Name)]
		}
	}
}

// readSitesFile loads {"machines": {"LLMS": "Muscle Shoals"}, "ignore": ["Old
// switch"]}. A missing file is normal; a broken one is logged and ignored.
func readSitesFile(path string) (fixed map[string]string, ignore map[string]bool) {
	fixed, ignore = map[string]string{}, map[string]bool{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fixed, ignore
	}
	var file struct {
		Machines map[string]string `json:"machines"`
		Ignore   []string          `json:"ignore"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		log.Printf("sites: %s is not valid JSON and was ignored: %v", path, err)
		return fixed, ignore
	}
	for _, name := range file.Ignore {
		ignore[strings.ToLower(strings.TrimSpace(name))] = true
	}
	for prefix, site := range file.Machines {
		fixed[strings.ToUpper(strings.TrimSpace(prefix))] = slugify(site)
	}
	return fixed, ignore
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

var wanGroup = regexp.MustCompile(`^(WAN ?\d*)\s*(?:\((.+)\))?`)

// splitWAN reads "WAN 1 (ATT Fiber)" as its label and its carrier.
func splitWAN(group string) (label, isp string, ok bool) {
	m := wanGroup.FindStringSubmatch(group)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
}
