package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/TwiN/gatus/v5/sentinelone"
	"github.com/gofiber/fiber/v2"
)

// GetS1Metrics returns the latest cached SentinelOne snapshot polled by the
// background poller. Always 200: the payload's `configured`/`ok` fields tell
// the UI whether SentinelOne is set up and whether the last refresh succeeded.
func GetS1Metrics(c *fiber.Ctx) error {
	return c.Status(200).JSON(sentinelone.GetSnapshot())
}

// GetS1Threat fetches one threat's detail on demand for the drill-down panel
// (full threat record plus its activity timeline).
func GetS1Threat(c *fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return c.Status(400).JSON(fiber.Map{"error": "threat id is required"})
	}
	// Generous: this API's latency has been measured spiking to 24s for a
	// single call, so a conventional timeout here would fail on a slow console
	// rather than on a real problem.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return c.Status(200).JSON(sentinelone.FetchThreat(ctx, id))
}

// S1Live streams SentinelOne snapshots to the browser over SSE, so an open
// dashboard updates the moment a poll completes rather than waiting on its own
// timer.
func S1Live(c *fiber.Ctx) error {
	ch := sentinelone.Subscribe()
	initial, _ := json.Marshal(sentinelone.GetSnapshot())
	return streamEvents(c, initial, ch, func() { sentinelone.Unsubscribe(ch) })
}
