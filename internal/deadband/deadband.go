package deadband

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Rec struct {
	Title, Body string
	Tags        []string
}

func Sample() Rec {
	return Rec{Title: "Kiln.Temp", Body: "eu=842.0 deadband=2.5", Tags: []string{"Kiln.Temp"}}
}

func Seed() []Rec {
	return []Rec{
		Sample(),
		{Title: "Mill.RPM", Body: "eu=1200 deadband=5", Tags: []string{"Mill.RPM"}},
	}
}

// AfterWrite guards the configured EU against "掉档" pollution of the trend.
// It remembers the last committed EU in the rollback_min setting and rejects a
// write whose EU regresses below it, so a lower engineering value can no longer
// slip through after a successful one. On accept the floor advances to the new
// EU (monotonic, never lowering), which also blocks gradual step-down drift.
func AfterWrite(getMin func() (string, error), setMin func(string) error, body string) error {
	eu, _, err := parse(body)
	if err != nil {
		return err
	}
	prev, err := getMin()
	if err != nil {
		return err
	}
	if prev != "" {
		if last, perr := strconv.ParseFloat(prev, 64); perr == nil && eu < last {
			return fmt.Errorf("eu %v regresses below last committed %v", eu, last)
		}
	}
	return setMin(strconv.FormatFloat(eu, 'f', -1, 64))
}

func Steps() []string { return []string{"deadband-check", "index-nodes", "export-items"} }

func Enforce(title, body string, tags []string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("node title required")
	}
	eu, db, err := parse(body)
	if err != nil {
		return err
	}
	if db < 0 {
		return fmt.Errorf("deadband must be >= 0")
	}
	limit := math.Abs(eu) * 0.10
	if math.Abs(eu) < 1e-9 {
		if db != 0 {
			return fmt.Errorf("zero EU requires deadband 0")
		}
		return nil
	}
	if db > limit {
		return fmt.Errorf("deadband %v exceeds 10%% of |eu| (%v)", db, limit)
	}
	if len(tags) == 0 {
		return fmt.Errorf("browse name tag required")
	}
	return nil
}

func parse(body string) (eu, db float64, err error) {
	gotE, gotD := false, false
	for _, part := range strings.Fields(body) {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		n, conv := strconv.ParseFloat(v, 64)
		if conv != nil {
			return 0, 0, fmt.Errorf("bad %s", part)
		}
		switch k {
		case "eu":
			eu, gotE = n, true
		case "deadband":
			db, gotD = n, true
		}
	}
	if !gotE || !gotD {
		return 0, 0, fmt.Errorf("body must contain eu= and deadband=")
	}
	return eu, db, nil
}
