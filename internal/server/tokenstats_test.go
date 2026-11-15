package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"exe/internal/config"
)

// A token's day on chain: buys and sells added, the organic part apart,
// one Jupiter call for every app token, kept a minute and shared by all of
// them, the last answer served when Jupiter fails, and the key sent.
func TestTokenStats(t *testing.T) {
	var hits atomic.Int32
	var status atomic.Int32
	var lastKey, lastQuery atomic.Value
	jup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		lastKey.Store(r.Header.Get("x-api-key"))
		lastQuery.Store(r.URL.Query().Get("query"))
		if c := status.Load(); c != 0 {
			w.WriteHeader(int(c))
			return
		}
		fmt.Fprintf(w, `[{"id":"%s","liquidity":2700000,"updatedAt":"2026-11-15T14:09:03Z","stats24h":{"buyVolume":13000000,"sellVolume":12850000,"buyOrganicVolume":450000,"sellOrganicVolume":300000}},
			{"id":"%s","liquidity":7.8e8,"stats24h":{"buyVolume":1.3e9,"sellVolume":1.2e9}},
			{"id":"NotOneOfOurs","stats24h":{"buyVolume":5}}]`, solanaMints["SPCX"], solanaMints["SOL"])
	}))
	defer jup.Close()
	oldK, oldL := jupiterTokensURL, jupiterTokensLiteURL
	jupiterTokensURL, jupiterTokensLiteURL = jup.URL+"/api", jup.URL+"/lite"
	defer func() { jupiterTokensURL, jupiterTokensLiteURL = oldK, oldL }()

	s := New(&config.Config{Jupiter: config.JupiterConfig{APIKey: "k1"}}, nil, nil, "", t.TempDir())
	get := func(q string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		s.handleTokenStats(rec, httptest.NewRequest(http.MethodGet, "/v1/prices/stats"+q, nil))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := get("?token=spcx")
	st, _ := out["stats"].(map[string]any)
	if code != http.StatusOK || out["token"] != "SPCX" || out["source"] != "jupiter" || st["volume_24h"] != 25850000.0 ||
		st["organic_volume_24h"] != 750000.0 || st["liquidity"] != 2700000.0 {
		t.Fatalf("SPCX: %d %v", code, out)
	}
	if lastKey.Load() != "k1" {
		t.Errorf("key: %v", lastKey.Load())
	}
	if q := strings.Split(lastQuery.Load().(string), ","); len(q) != len(alertTokens) {
		t.Errorf("one call for every app token: %v", q)
	}
	if _, out := get("?token=SOL"); hits.Load() != 1 || out["stats"].(map[string]any)["volume_24h"] != 2.5e9 {
		t.Errorf("SOL from the same call: %d calls, %v", hits.Load(), out)
	}
	if code, _ := get("?token=PUMP"); code != http.StatusBadGateway {
		t.Errorf("PUMP, absent from the answer: %d, want 502", code)
	}
	if code, _ := get("?token=DOGE"); code != http.StatusBadRequest {
		t.Errorf("DOGE: %d, want 400", code)
	}
	// a minute later Jupiter refuses: the last answer still serves
	status.Store(http.StatusTooManyRequests)
	s.tokenStats.at = s.tokenStats.at.Add(-tokenStatsTTL)
	if code, out := get("?token=SPCX"); code != http.StatusOK || hits.Load() != 2 || out["stats"].(map[string]any)["volume_24h"] != 25850000.0 {
		t.Errorf("stale over none: %d, %d calls, %v", code, hits.Load(), out)
	}
	// with nothing to fall back on, the failure is the answer
	s2 := New(&config.Config{}, nil, nil, "", t.TempDir())
	rec := httptest.NewRecorder()
	s2.handleTokenStats(rec, httptest.NewRequest(http.MethodGet, "/v1/prices/stats?token=SPCX", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "429") || lastKey.Load() != "" {
		t.Errorf("keyless, refused: %d %s (key %v)", rec.Code, rec.Body, lastKey.Load())
	}
}
