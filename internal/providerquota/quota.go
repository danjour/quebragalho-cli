package providerquota

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Snapshot struct {
	Pools     []Pool
	FetchedAt time.Time
}

type Pool struct {
	ID          string
	Label       string
	Description string
	URL         string
	State       string
	Meters      []Meter
}

type Meter struct {
	ID          string
	Label       string
	UsedPercent *float64
	Used        *float64
	Limit       *float64
	Remaining   *float64
	Unit        string
	Window      string
	ResetsAt    time.Time
	Status      string
	Disabled    bool
}

func floatPtr(v float64) *float64 {
	c := v
	return &c
}

func ParseAntigravityJSON(data []byte) (Snapshot, error) {
	var root struct {
		Command struct {
			Data struct {
				Description string `json:"description"`
				Groups      []struct {
					Name        string `json:"name"`
					Description string `json:"description"`
					Buckets     []struct {
						ID                string   `json:"id"`
						Name              string   `json:"name"`
						Description       string   `json:"description"`
						Window            string   `json:"window"`
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
						Disabled          bool     `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{FetchedAt: time.Now()}
	for _, g := range root.Command.Data.Groups {
		pool := Pool{
			ID:          strings.TrimSpace(g.Name),
			Label:       strings.TrimSpace(g.Name),
			Description: strings.TrimSpace(g.Description),
			State:       "available",
		}
		for _, b := range g.Buckets {
			m := Meter{
				ID:       strings.TrimSpace(b.ID),
				Label:    strings.TrimSpace(b.Name),
				Window:   antigravityWindow(strings.TrimSpace(b.Window)),
				Disabled: b.Disabled,
			}
			if b.RemainingFraction != nil {
				v := (1 - *b.RemainingFraction) * 100
				if v < 0 {
					v = 0
				}
				if v > 100 {
					v = 100
				}
				m.UsedPercent = floatPtr(v)
			}
			if strings.TrimSpace(b.ResetTime) != "" {
				if t, err := time.Parse(time.RFC3339, strings.TrimSpace(b.ResetTime)); err == nil {
					m.ResetsAt = t
				}
			}
			pool.Meters = append(pool.Meters, m)
		}
		snap.Pools = append(snap.Pools, pool)
	}
	if len(snap.Pools) == 0 {
		return Snapshot{}, fmt.Errorf("antigravity usage has no groups")
	}
	return snap, nil
}

func antigravityWindow(w string) string {
	lw := strings.ToLower(strings.TrimSpace(w))
	switch lw {
	case "5h", "5-hour", "5 hour", "five hour":
		return "PT5H"
	case "weekly", "week", "7d", "p7d":
		return "P7D"
	case "daily", "day", "1d", "p1d":
		return "P1D"
	case "monthly", "month", "30d", "p30d", "p1m":
		return "P30D"
	}
	if strings.HasSuffix(lw, "h") {
		num := strings.TrimSuffix(lw, "h")
		num = strings.TrimSpace(num)
		if n, err := strconv.Atoi(num); err == nil && n > 0 {
			return fmt.Sprintf("PT%dH", n)
		}
	}
	if strings.HasSuffix(lw, "d") {
		num := strings.TrimSuffix(lw, "d")
		num = strings.TrimSpace(num)
		if n, err := strconv.Atoi(num); err == nil && n > 0 {
			return fmt.Sprintf("P%dD", n)
		}
	}
	return ""
}
