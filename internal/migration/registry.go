package migration

import (
	"fmt"
	"strings"

	"github.com/Rinascimento-Tech/miaasd/internal/tabular"
)

const detectThreshold = 35

// DefaultRegistry holds all built-in MiaASD migration adapters in display order.
var DefaultRegistry = NewRegistry(
	NewGenericAdapter(),
	NewGoleeAdapter(),
	NewAssoFacileAdapter(),
	NewSportclubbyAdapter(),
	NewTeamSystemAdapter(),
	NewTeamArtistAdapter(),
	NewGeplassAdapter(),
	NewSportEasyAdapter(),
	NewSportrickAdapter(),
	NewBookyWayAdapter(),
)

// Registry manages registered MigrationAdapter instances.
type Registry struct {
	adapters []MigrationAdapter
	byID     map[string]MigrationAdapter
}

// NewRegistry creates a new adapter registry.
func NewRegistry(adapters ...MigrationAdapter) *Registry {
	r := &Registry{byID: map[string]MigrationAdapter{}}
	for _, a := range adapters {
		r.Register(a)
	}
	return r
}

// Register adds or replaces an adapter in the registry.
func (r *Registry) Register(a MigrationAdapter) {
	id := strings.ToLower(strings.TrimSpace(a.Info().ID))
	if _, exists := r.byID[id]; !exists {
		r.adapters = append(r.adapters, a)
	} else {
		for i, existing := range r.adapters {
			if strings.EqualFold(existing.Info().ID, id) {
				r.adapters[i] = a
				break
			}
		}
	}
	r.byID[id] = a
}

// List returns metadata for all registered adapters in display order.
func (r *Registry) List() []AdapterInfo {
	out := make([]AdapterInfo, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, a.Info())
	}
	return out
}

// Get looks up an adapter by ID.
func (r *Registry) Get(id string) (MigrationAdapter, bool) {
	a, ok := r.byID[strings.ToLower(strings.TrimSpace(id))]
	return a, ok
}

// Detect picks the highest-confidence competitor adapter for the parsed sheets,
// falling back to "generic" when no competitor meets the confidence threshold.
func (r *Registry) Detect(sheets []tabular.Sheet) (MigrationAdapter, int, bool) {
	var best MigrationAdapter
	bestScore := 0
	for _, a := range r.adapters {
		if a.Info().ID == "generic" {
			continue
		}
		score := a.Detect(sheets)
		if score > bestScore {
			bestScore = score
			best = a
		}
	}
	if best != nil && bestScore >= detectThreshold {
		return best, bestScore, true
	}
	gen, _ := r.Get("generic")
	return gen, 0, false
}

// Parse parses raw file bytes using the requested presetID ("" or "auto" triggers auto-detection).
func (r *Registry) Parse(filename string, data []byte, presetID string, customMapping map[string]string) (*ParseResult, error) {
	sheets, err := tabular.ParseWorkbook(filename, data)
	if err != nil {
		return nil, err
	}

	var adapter MigrationAdapter
	var confidence int
	var autoDetected bool

	presetID = strings.ToLower(strings.TrimSpace(presetID))
	if presetID == "" || presetID == "auto" {
		adapter, confidence, autoDetected = r.Detect(sheets)
	} else {
		var ok bool
		adapter, ok = r.Get(presetID)
		if !ok {
			return nil, fmt.Errorf("preset di migrazione non trovato: %s", presetID)
		}
		confidence = adapter.Detect(sheets)
	}

	res, err := adapter.Parse(sheets, customMapping)
	if err != nil {
		return nil, err
	}
	if attachments, err := tabular.ExtractZIPAttachments(filename, data); err == nil && len(attachments) > 0 {
		AttachBundleFiles(res, attachments)
	}
	res.AutoDetected = autoDetected
	res.Confidence = confidence
	return res, nil
}
