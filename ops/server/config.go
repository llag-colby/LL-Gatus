package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the service reads from its environment.
type Config struct {
	Listen string
	// EngineURL is the current dashboard. It keeps running every check; this
	// service only ever sends it GET requests.
	EngineURL string
	// EnginePublicURL is where a browser can reach it, for "open in the current
	// dashboard" links. Empty means same host, port 8080.
	EnginePublicURL string
	S1URL           string
	S1Token         string
	// Hide drops whole groups, by name. Hypervisors is hidden on the current
	// dashboard, so it starts hidden here too.
	Hide map[string]bool
	// SitesFile optionally maps machine names to sites (see sites.go).
	SitesFile string
	Version   string
	Timezone  *time.Location
}

// Version is stamped in at build time.
var Version = "dev"

func loadConfig() Config {
	env := func(key, fallback string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return fallback
	}
	hide := map[string]bool{}
	for _, name := range strings.Split(env("OPS_HIDE", "Hypervisors"), ",") {
		if name = strings.TrimSpace(name); name != "" && name != "none" {
			hide[strings.ToLower(name)] = true
		}
	}
	loc, err := time.LoadLocation(env("TZ", "America/Chicago"))
	if err != nil {
		loc = time.UTC
	}
	port := env("PORT", "8090")
	if _, err := strconv.Atoi(port); err != nil {
		port = "8090"
	}
	return Config{
		Listen:          ":" + port,
		EngineURL:       strings.TrimRight(env("ENGINE_URL", "http://gatus:8080"), "/"),
		EnginePublicURL: strings.TrimRight(env("ENGINE_PUBLIC_URL", ""), "/"),
		S1URL:           strings.TrimRight(env("S1_BASE_URL", ""), "/"),
		S1Token:         env("S1_API_TOKEN", ""),
		Hide:            hide,
		SitesFile:       env("SITES_FILE", "/config/sites.json"),
		Version:         Version,
		Timezone:        loc,
	}
}
