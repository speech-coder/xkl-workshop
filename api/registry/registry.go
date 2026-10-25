// Package registry knows which DSP services exist and what each can do.
//
// W22: the YAML registers endpoints; capabilities are DISCOVERED by calling
// each service's /capabilities. Nothing here declares what an analyzer takes -
// that would be a second authority for facts the service already publishes,
// and the two would drift silently because nothing fails when they disagree.
package registry

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/speech-coder/xkl-workshop/api/config"
)

// maxCapabilitiesBody bounds what a service may answer to /capabilities: a few kilobytes of analyzers and their schemas.
const maxCapabilitiesBody = 4 << 20

// Analyzer is one analysis a service offers, as the service describes it.
// The schema is passed through verbatim so a client can build a parameter form
// from it without this package understanding JSON Schema.
type Analyzer struct {
	Type          string         `json:"type"`
	Deps          []string       `json:"deps"`
	SalientParams []string       `json:"salient_params"`
	SalientShort  []string       `json:"salient_short"`
	ParamSchema   jsontext.Value `json:"param_schema"`
}

// Status of one service, as last observed.
type Status struct {
	Name      string     `json:"name"`
	BaseURL   string     `json:"base_url"`
	Reachable bool       `json:"reachable"`
	Error     string     `json:"error,omitempty"`
	Analyzers []Analyzer `json:"analyzers"`
	CheckedAt time.Time  `json:"checked_at"`
}

// Registry holds the current view. A service being down is a service with no
// analyzers, never a fatal condition: the orchestrator serves what it can and
// reports the rest as unavailable.
type Registry struct {
	client   *http.Client
	services []config.Service

	mu     sync.RWMutex
	status map[string]Status
}

func New(services []config.Service, timeout time.Duration) *Registry {
	return &Registry{
		client:   &http.Client{Timeout: timeout},
		services: services,
		status:   make(map[string]Status, len(services)),
	}
}

// Refresh asks every service what it can do. Errors are recorded per service
// rather than returned, because one unreachable service must not deny the
// others - that is the difference between degraded and down.
func (r *Registry) Refresh(ctx context.Context) {
	var wg sync.WaitGroup
	for _, svc := range r.services {
		wg.Add(1)
		go func(svc config.Service) {
			defer wg.Done()
			st := r.probe(ctx, svc)
			r.mu.Lock()
			r.status[svc.Name] = st
			r.mu.Unlock()
		}(svc)
	}
	wg.Wait()
}

func (r *Registry) probe(ctx context.Context, svc config.Service) Status {
	st := Status{Name: svc.Name, BaseURL: svc.BaseURL, CheckedAt: time.Now().UTC()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		svc.BaseURL+"/capabilities", nil)
	if err != nil {
		st.Error = fmt.Sprintf("build request: %v", err)
		return st
	}
	resp, err := r.client.Do(req)
	if err != nil {
		st.Error = fmt.Sprintf("unreachable: %v", err)
		return st
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		st.Error = fmt.Sprintf("/capabilities returned %s", resp.Status)
		return st
	}
	var body struct {
		Analyzers []Analyzer `json:"analyzers"`
	}
	// Read to the end (v2 refuses what follows the value), so bounded: a service that never stops is not a reachable one.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCapabilitiesBody+1))
	if err != nil {
		st.Error = fmt.Sprintf("read /capabilities: %v", err)
		return st
	}
	if len(raw) > maxCapabilitiesBody {
		st.Error = fmt.Sprintf("/capabilities is larger than %d bytes", maxCapabilitiesBody)
		return st
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		st.Error = fmt.Sprintf("decode /capabilities: %v", err)
		return st
	}
	st.Reachable = true
	st.Analyzers = body.Analyzers
	return st
}

// Statuses returns a copy, so a caller cannot mutate the registry's view by
// holding on to what it was handed.
func (r *Registry) Statuses() []Status {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Status, 0, len(r.status))
	for _, svc := range r.services {
		if st, ok := r.status[svc.Name]; ok {
			out = append(out, st)
		}
	}
	return out
}

// FindAnalyzer reports which service offers an analysis type. Returns the
// service and true, or false when no reachable service offers it.
func (r *Registry) FindAnalyzer(analysisType string) (config.Service, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, svc := range r.services {
		st, ok := r.status[svc.Name]
		if !ok || !st.Reachable {
			continue
		}
		for _, a := range st.Analyzers {
			if a.Type == analysisType {
				return svc, true
			}
		}
	}
	return config.Service{}, false
}

// Poll refreshes on a ticker until the context is cancelled.
func (r *Registry) Poll(ctx context.Context, every time.Duration) {
	r.Refresh(ctx)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.Refresh(ctx)
		}
	}
}
