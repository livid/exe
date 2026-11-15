package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// A token's day on chain, for the Solana app's head: the dollar volume of
// its trades over 24 hours across every Solana pool, the part of it
// Jupiter counts as organic (not bots'), and its liquidity — Jupiter's
// Tokens API, the figures explorers such as Orb show.
//
// GET /v1/prices/stats?token=SPCX answers one token. One Jupiter call
// fetches all the app's tokens at once and is kept a minute, so every
// desktop on the node, and every token they switch to, shares it: the
// keyed API allows only a few calls a minute. A failed call serves the
// last answer it has.

var (
	jupiterTokensURL     = "https://api.jup.ag/tokens/v2/search"      // with the config's jupiter.api_key
	jupiterTokensLiteURL = "https://lite-api.jup.ag/tokens/v2/search" // keyless, rate-limited
)

const tokenStatsTTL = time.Minute

type tokenStats struct {
	Volume24h        float64   `json:"volume_24h"`         // dollars bought and sold
	OrganicVolume24h float64   `json:"organic_volume_24h"` // the part Jupiter does not count as bots'
	Liquidity        float64   `json:"liquidity"`          // dollars in its pools
	UpdatedAt        time.Time `json:"updated_at"`         // Jupiter's own time for the figures
}

type tokenStatsEntry struct {
	at  time.Time
	all map[string]tokenStats // by symbol
}

func (s *Server) handleTokenStats(w http.ResponseWriter, r *http.Request) {
	tok := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("token")))
	if tok == "" {
		tok = "SOL"
	}
	if !isAppToken(tok) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("token is one of %s", strings.Join(alertTokens, ", ")))
		return
	}
	// one fetch at a time: a desktop that asks while another's fetch is
	// out waits for its answer rather than spending a call of its own
	s.tokenStatsMu.Lock()
	defer s.tokenStatsMu.Unlock()
	e := s.tokenStats
	if e.all == nil || time.Since(e.at) >= tokenStatsTTL {
		all, err := fetchTokenStats(r.Context(), s.Config().Jupiter.APIKey)
		switch {
		case err == nil:
			e = tokenStatsEntry{at: time.Now(), all: all}
			s.tokenStats = e
		case e.all == nil:
			writeErr(w, http.StatusBadGateway, err)
			return
		}
	}
	st, ok := e.all[tok]
	if !ok {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("jupiter has no figures for %s", tok))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "source": "jupiter", "stats": st, "fetched_at": e.at.UTC()})
}

// fetchTokenStats asks Jupiter's Tokens API for every app token by mint, in
// one call.
func fetchTokenStats(ctx context.Context, key string) (map[string]tokenStats, error) {
	bySym := map[string]string{} // mint → symbol
	mints := make([]string, 0, len(alertTokens))
	for _, t := range alertTokens {
		if m := solanaMints[t]; m != "" {
			bySym[m] = t
			mints = append(mints, m)
		}
	}
	base := jupiterTokensLiteURL
	if key != "" {
		base = jupiterTokensURL
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", base+"?query="+strings.Join(mints, ","), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "exe")
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	res, err := pricesClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jupiter: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("jupiter: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jupiter answered %d", res.StatusCode)
	}
	var v []struct {
		ID        string    `json:"id"`
		Liquidity float64   `json:"liquidity"`
		UpdatedAt time.Time `json:"updatedAt"`
		Stats24h  struct {
			BuyVolume, SellVolume               float64
			BuyOrganicVolume, SellOrganicVolume float64
		} `json:"stats24h"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("jupiter tokens: %w", err)
	}
	out := map[string]tokenStats{}
	for _, t := range v {
		sym, ok := bySym[t.ID] // a search can answer more than it was asked
		if !ok {
			continue
		}
		d := t.Stats24h
		out[sym] = tokenStats{Volume24h: d.BuyVolume + d.SellVolume, OrganicVolume24h: d.BuyOrganicVolume + d.SellOrganicVolume,
			Liquidity: t.Liquidity, UpdatedAt: t.UpdatedAt}
	}
	return out, nil
}
