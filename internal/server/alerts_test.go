package server

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The rule, minute by minute on a clock: a hit must hold two minutes, a
// token re-arms only a full hour-threshold away from its last alert, thirty
// minutes of quiet between alerts, the day's later alerts need bigger moves,
// the fifth in 24 hours is held back and rides along with the next one.
func TestAlertRule(t *testing.T) {
	st := &alertState{Samples: map[string][]priceSample{}, PrevHit: map[string]bool{}, NextID: 1}
	t0 := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	feed := func(minute int, p float64) *alertRec {
		now := t0.Add(time.Duration(minute) * time.Minute)
		st.Samples["SOL"] = appendSample(st.Samples["SOL"], priceSample{T: now.Unix(), P: p}, now)
		return alertStep(st, "SOL", now)
	}
	quiet := func(from, to int, p float64) {
		for m := from; m <= to; m++ {
			if r := feed(m, p); r != nil {
				t.Fatalf("minute %d at %v: unexpected alert %+v", m, p, *r)
			}
		}
	}
	quiet(0, 89, 100)
	// +2.6% against an hour ago: the first minute is only a hit, the second alerts
	if r := feed(90, 102.6); r != nil {
		t.Fatalf("fired on the first minute of a hit: %+v", *r)
	}
	r := feed(91, 102.6)
	if r == nil || r.Window != "1h" || r.K != 1 || r.From != 100 || r.Change < 2.5 {
		t.Fatalf("first alert: %+v", r)
	}
	// holding there is not news: the ladder wants a full 2.5% from 102.6
	quiet(92, 123, 102.7)
	// a second leg to 105.3 is 2.6% up the ladder, and +5.3% on the hour beats the 1.5x threshold
	feed(124, 105.3)
	r = feed(125, 105.3)
	if r == nil || r.K != 2 {
		t.Fatalf("second alert: %+v", r)
	}
	// straight on to 108.5 qualifies on size but not on time: 30 minutes of quiet first
	quiet(126, 154, 108.5)
	r = feed(155, 108.5)
	if r == nil || r.K != 3 {
		t.Fatalf("third alert after the cooldown: %+v", r)
	}
	quiet(156, 185, 108.5)
	feed(186, 115)
	r = feed(187, 115)
	if r == nil || r.K != 4 {
		t.Fatalf("fourth alert: %+v", r)
	}
	// the fifth move of the day is held back (the hit was already holding at 115, so it lands at once)
	quiet(188, 217, 115)
	r = feed(218, 122)
	if r == nil || !r.HeldBack {
		t.Fatalf("fifth move should be held back: %+v", r)
	}
	// a flat day passes with nothing more (the 24h window is up +22% but the ladder holds)
	quiet(219, 1598, 122)
	// three alerts aged out: the next one is allowed, and carries the held-back one
	r = feed(1599, 130)
	if r == nil || r.HeldBack || r.Unreported != 1 || r.K != 2 || r.Window != "1h" {
		t.Fatalf("after the window freed: %+v", r)
	}
	title, body := alertText(r, t0.Add(1599*time.Minute))
	if title != "SOL +6.6% in the last hour" {
		t.Errorf("title %q", title)
	}
	for _, want := range []string{"$130.00, from $122.00", "2nd of 4 today", "1 more move went unreported"} {
		if !strings.Contains(body, want) {
			t.Errorf("body %q lacks %q", body, want)
		}
	}
	// nothing fires without a token's own rule
	st.Samples["XYZ"] = []priceSample{{T: t0.Unix(), P: 1}}
	if alertStep(st, "XYZ", t0) != nil {
		t.Error("unknown token alerted")
	}
}

// An ecosystem token's text carries its price in SOL and the move in SOL terms.
func TestAlertTextEcosystem(t *testing.T) {
	rec := &alertRec{Token: "PUMP", Window: "1h", Change: 10.28, Price: 0.004688, From: 0.004251, Day: 21.14, InSOL: 0.0000493, SOLChange: 8.1, K: 1}
	title, body := alertText(rec, time.Now())
	if title != "PUMP +10.3% in the last hour" {
		t.Errorf("title %q", title)
	}
	if body != "$0.004688 = 0.00004930 SOL (+8.1% in SOL) · 24h +21.1% · 1st of 4 today" {
		t.Errorf("body %q", body)
	}
	held := &alertRec{Token: "SKR", Window: "24h", Change: -31, Price: 0.0206, From: 0.0299, HeldBack: true}
	_, body = alertText(held, time.Now())
	if !strings.Contains(body, "held back") || strings.Contains(body, "of 4 today") {
		t.Errorf("held-back body %q", body)
	}
}

func TestAlertNumberFormats(t *testing.T) {
	for v, want := range map[float64]string{1234.5: "$1,234.50", 97.1: "$97.10", 0.19655: "$0.1966", 0.003506: "$0.003506", 0.0000361: "$0.00003610"} {
		if got := fmtUSD(v); got != want {
			t.Errorf("fmtUSD(%v) = %q, want %q", v, got, want)
		}
	}
	if fmtPct(-3.75) != "−3.8%" || fmtPct(0.04) != "+0.0%" {
		t.Errorf("fmtPct: %q %q", fmtPct(-3.75), fmtPct(0.04))
	}
}

// A sample only counts as "an hour ago" within the tolerance.
func TestSampleNear(t *testing.T) {
	now := time.Date(2026, 9, 16, 12, 0, 0, 0, time.UTC)
	xs := []priceSample{{T: now.Add(-70 * time.Minute).Unix(), P: 1}, {T: now.Add(-62 * time.Minute).Unix(), P: 2}, {T: now.Add(-50 * time.Minute).Unix(), P: 3}}
	if s := sampleNear(xs, now.Add(-time.Hour)); s == nil || s.P != 2 {
		t.Fatalf("nearest: %+v", s)
	}
	if s := sampleNear(xs[:1], now.Add(-time.Hour)); s != nil {
		t.Fatalf("70 minutes ago is not an hour ago: %+v", s)
	}
	if s := sampleNear(nil, now); s != nil {
		t.Fatal("empty")
	}
}

// The Solana app's own token has its day of samples like the ticker's and
// its rule; a token neither follows is refused.
func TestPriceHistoryAppOnly(t *testing.T) {
	s := &Server{alerts: &alertState{Samples: map[string][]priceSample{
		"SPCX": {{T: 1793466000, P: 138.5}}, "SOL": {{T: 1793466000, P: 72}},
	}}}
	get := func(q string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		s.handlePriceHistory(rec, httptest.NewRequest(http.MethodGet, "/v1/prices/history"+q, nil))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := get("?token=spcx")
	if rule, _ := out["rule"].(map[string]any); code != http.StatusOK || out["token"] != "SPCX" || len(out["samples"].([]any)) != 1 || rule["hour"] != 3.0 || rule["day"] != 6.0 {
		t.Errorf("SPCX: %d %v", code, out)
	}
	if code, _ := get("?token=DOGE"); code != http.StatusBadRequest {
		t.Errorf("DOGE: %d, want 400", code)
	}
}

// SPCX alerts by its own rule on its own samples, and, like the ecosystem
// tokens, says its price in SOL and the move in SOL terms: +3.2% in
// dollars while SOL rose 1.4% is +1.8% in SOL.
func TestAlertAppOnlyToken(t *testing.T) {
	st := &alertState{Samples: map[string][]priceSample{}, PrevHit: map[string]bool{}, NextID: 1}
	t0 := time.Date(2026, 11, 12, 13, 0, 0, 0, time.UTC)
	var r *alertRec
	for m := 0; m <= 95; m++ {
		now := t0.Add(time.Duration(m) * time.Minute)
		p, sol := 140.0, 72.0
		if m >= 94 { // the US open: +3.2% within the hour
			p, sol = 144.5, 73.0
		}
		st.Samples["SOL"] = appendSample(st.Samples["SOL"], priceSample{T: now.Unix(), P: sol}, now)
		st.Samples["SPCX"] = appendSample(st.Samples["SPCX"], priceSample{T: now.Unix(), P: p}, now)
		if got := alertStep(st, "SPCX", now); got != nil {
			if r != nil || m != 95 {
				t.Fatalf("minute %d: %+v", m, *got)
			}
			r = got
		}
	}
	if r == nil || r.Window != "1h" || math.Abs(r.SOLChange-1.80) > 0.01 {
		t.Fatalf("the alert: %+v", r)
	}
	r.InSOL = 144.5 / 73 // the tick sets it from the SPCX-SOL quote
	title, body := alertText(r, t0.Add(95*time.Minute))
	if title != "SPCX +3.2% in the last hour" || body != "$144.50 = 1.979 SOL (+1.8% in SOL) · 1st of 4 today" {
		t.Errorf("text: %q / %q", title, body)
	}
	// a 2.9% hour is not news for it
	st2 := &alertState{Samples: map[string][]priceSample{}, PrevHit: map[string]bool{}, NextID: 1}
	for m := 0; m <= 95; m++ {
		now := t0.Add(time.Duration(m) * time.Minute)
		p := 140.0
		if m >= 94 {
			p = 144.06
		}
		st2.Samples["SPCX"] = appendSample(st2.Samples["SPCX"], priceSample{T: now.Unix(), P: p}, now)
		if got := alertStep(st2, "SPCX", now); got != nil {
			t.Fatalf("a 2.9%% hour alerted: %+v", *got)
		}
	}
}

// ANT is on the ticker and in the app with no rule yet: it has its day of
// samples and a null rule, and no move of its, however big, alerts.
func TestTokenWithoutRule(t *testing.T) {
	if _, ok := alertRules["ANT"]; ok {
		t.Skip("ANT has a rule now: this test was for the time before it")
	}
	st := &alertState{Samples: map[string][]priceSample{}, PrevHit: map[string]bool{}, NextID: 1}
	t0 := time.Date(2026, 11, 20, 13, 0, 0, 0, time.UTC)
	for m := 0; m <= 95; m++ {
		now := t0.Add(time.Duration(m) * time.Minute)
		p := 88.0
		if m >= 90 {
			p = 120 // +36% within the hour
		}
		st.Samples["SOL"] = appendSample(st.Samples["SOL"], priceSample{T: now.Unix(), P: 72}, now)
		st.Samples["ANT"] = appendSample(st.Samples["ANT"], priceSample{T: now.Unix(), P: p}, now)
		if got := alertStep(st, "ANT", now); got != nil {
			t.Fatalf("minute %d: a token with no rule alerted: %+v", m, *got)
		}
	}
	s := &Server{alerts: st}
	rec := httptest.NewRecorder()
	s.handlePriceHistory(rec, httptest.NewRequest(http.MethodGet, "/v1/prices/history?token=ant", nil))
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out["token"] != "ANT" || len(out["samples"].([]any)) != 96 || out["rule"] != nil {
		t.Errorf("ANT's history: %d token %v, %d samples, rule %v", rec.Code, out["token"], len(out["samples"].([]any)), out["rule"])
	}
}

// The sampler fills the price cache under alertPairs, and the tile asks
// for PX_PAIRS: the two must be the same list in the same order, or every
// desk's poll misses the cache and goes to Coinbase itself. The tile's
// tokens are the sampler's too.
func TestTickerPairsMatchDesk(t *testing.T) {
	page, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	list := func(name string) string {
		m := regexp.MustCompile(`const ` + name + ` = \[([^\]]*)\];`).FindSubmatch(page)
		if m == nil {
			t.Fatalf("%s not found in index.html", name)
		}
		return strings.NewReplacer(`"`, "", " ", "").Replace(string(m[1]))
	}
	if got := list("PX_PAIRS"); got != alertPairs {
		t.Errorf("PX_PAIRS %s, alertPairs %s", got, alertPairs)
	}
	if got := list("PX_TOKENS"); got != strings.Join(alertTokens, ",") {
		t.Errorf("PX_TOKENS %s, alertTokens %v", got, alertTokens)
	}
	for _, tok := range alertTokens {
		if hasSOLCross(tok) != (tok != "SOL") {
			t.Errorf("hasSOLCross(%s) = %v: every token but SOL has its SOL cross rate", tok, hasSOLCross(tok))
		}
	}
}
