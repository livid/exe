# Price alerts for the ticker

*Built 2026-09-16: `internal/server/alerts.go` (the sampler and the rule),
`internal/server/webpush.go` (delivery), the ticker's menu in `ui/index.html`
and the push handlers in `ui/sw.js`. The numbers come from
`docs/price-alerts-calibrate.py`, which fetches a month of five-minute
candles from Coinbase (Aug 17 to Sep 16, 2026, UTC; SPCX's from Jupiter's
charts, Oct 16 to Nov 15) and replays the rule below; rerun it when a
token's temperament changes.*

The Control Strip's ticker shows SOL, PUMP, MET, SKR, SPCX and ANT when you
look. This is the other half: a notification when one of them moves in a way
worth looking at, and never more than four per token in any 24 hours. (SPCX
joined the ticker and its alerts on 2026-11-15. ANT, Anthropic's tokenized
share, joined the ticker on 2026-11-20 with no rule: it began to trade on
2026-11-19, and a rule needs a month of its hours. It is sampled, and it
never alerts, until `alertRules` and `THRESHOLDS` have its line.)

## What counts as a move

A move earns a notification when it is rare for that token. The calibration
line is about the top half-percent of its hours or the top five percent of
its days over the trailing month (roughly four hourly sigmas or two daily
sigmas); Livid asked for a little more sensitivity, so the thresholds sit a
notch under that line:

| token | in one hour | in 24 hours | daily volatility, 30 days | the month replayed |
|---|---|---|---|---|
| SOL  | ±2.5% | ±6%  | 3.7%  | 12 alerts on 8 days, busiest day 3 |
| PUMP | ±5%   | ±12% | 8.4%  | 17 alerts on 14 days, busiest day 3 |
| MET  | ±6%   | ±15% | 12.4% | 10 alerts on 6 days, busiest day 4 |
| SKR  | ±8%   | ±25% | 17.3% (11.3% over the last 14 days) | 13 alerts on 6 days, the cap hit on the listing days |
| SPCX | ±3%   | ±6%  | 4.7% (Oct 16 to Nov 15) | 14 alerts on 11 days, busiest day 2 |

Read it as: SOL moving 2.5% within an hour, or 6% within a day, is news; for
PUMP it takes twice that; MET and SKR are noisier still. Three or four
alerts a week per token in a month like this one, none on most days.

- **Why two windows.** The hour catches a shock (SOL fell 6.8% in the hour
  to 05:35 UTC on Aug 22). The day catches a grind no single hour shows (SOL
  rose 14% over Aug 27 without an hour past 3%).
- **Why per token.** The same 2.5% is a three-sigma hour for SOL and an
  ordinary afternoon for SKR. One number for all four would either spam on
  the small caps or never speak about SOL.
- **The SKR caveat.** Its month contains its listing: 0.007 to 0.029 in four
  days, a 24-hour move of +195%. Its thresholds are set for the calmer
  regime since (daily volatility 11%, hours rarely past 9%), which is why
  they sit below what its 30-day distribution alone would say. Re-check
  next month.
- **The SPCX note.** SPCX is SpaceX's tokenized share (Backpack
  Securities), and it moves with the stock: over Sep 16 to Nov 15 its hours
  past 3% fell at 13:00 to 15:00 UTC, about the US open, on weekdays only.
  Its first weeks from Jun 12 were wilder (an hour of 20%, a day of 34.5%);
  the thresholds fit the months since, a notch under its top half-percent
  of hours (3.5%) and top five percent of days (7.7%). Coinbase does not
  list it, so its candles are Jupiter's.

## The rule

Everything runs in the daemon, whether or not a desktop is open.

1. **Sample.** Every minute, just past the whole minute, the spot price of
   the six USD pairs and the five SOL cross rates, from the same Coinbase
   call the ticker uses (Jupiter's price API for a pair Coinbase cannot
   quote, and for SPCX and ANT always); the sampler fills the `/v1/prices` cache, so the tiles' own
   polls cost nothing. It keeps 25 hours of samples per token and writes them with the alert state to `~/.exe/alerts-state.json` each
   minute, so a restart loses nothing.
2. **Measure.** For each token, the change against the sample nearest to 60
   minutes ago and to 24 hours ago, within ±3 minutes; a gap (Coinbase down,
   the daemon restarted) means that window is skipped this minute. A window
   is not evaluated until its reference exists, so a cold start sends no
   24-hour alerts in its first day.
3. **Hit.** |1h change| ≥ m·J or |24h change| ≥ m·D, where J and D are the
   token's two thresholds above and m is the escalation multiplier of
   step 7.
4. **Persist.** A hit must hold on two consecutive minutes. That costs a
   minute of latency and buys immunity to a bad tick.
5. **Cool down.** At least 30 minutes since the token's previous alert or
   held-back move.
6. **Re-arm.** The price must have moved at least J, the token's one-hour
   threshold, from the price at the previous alert, in either direction.
   Without this the rolling windows would fire every minute for as long as
   a trend lasts; with it, the next alert says something new: a further
   leg, or a reversal.
7. **Escalate.** Within a sliding 24-hour window, the k-th alert needs a
   bigger move: m = 1, 1.5, 2, 2 for k = 1 to 4. The first alert of the day
   is cheap; a wild day spends its budget on progressively bigger news
   instead of on its first three hours. SOL on Aug 22: a +12.0% day at
   04:30 (the second alert, m = 1.5 asked for 9%), then the −6.8% hour at
   05:35, which under m = 2 needed a 5% hour and had it.
8. **Cap.** At most 4 alerts per token in any trailing 24 hours. Sliding,
   not per calendar day, so a burst around midnight cannot double it. A
   move that qualifies while the budget is spent is held back and counted;
   the next alert that is allowed says "3 more moves went unreported".

The cap has a price and the replay shows it. On SKR's listing days the four
alerts were spent by 18:35 UTC on Aug 30, and eighteen further moves over
the next twenty hours went unreported, among them hours of +23%, +22%, +23%
and +29%. Four a day is the ceiling asked for; this is what it costs on the
one day in the month when it binds.

## The notification

Title and body, in the ticker's own number formats:

    SOL −6.8% in the last hour
    $93.67, from $100.50 · 24h +4.1% · 3rd of 4 today

    PUMP +8.6% in the last hour
    $0.004629 = 0.00004936 SOL (+7.9% in SOL) · 24h +18.2% · 2nd of 4 today

Every token but SOL carries its SOL price and its change in SOL over the
same window, so a move of its own can be told from a move of SOL's. SPCX,
a share, carries them too (its price in SOL is Jupiter's two dollar prices
divided). Alerts fire
on dollar moves only; a token flat in dollars while SOL moves is not news
about that token. A held-back move is recorded with "held back: the day's 4
alerts are spent" and never sent.

**Channel: Web Push to the installed desktop.** exe is a PWA with a service
worker; Home Screen web apps receive push on iOS since 16.4, and Android and
desktop browsers always have.

- The daemon makes a VAPID key pair once (`~/.exe/vapid.json`, mode 0600)
  and serves the public key at `GET /v1/push/key`.
- **Notify Me of Big Moves** in the ticker's menu asks the browser for
  permission (it must come from a click), subscribes through the worker's
  push manager, and `POST /v1/push/subscribe` stores the subscription in
  `~/.exe/push.json`, one per browser, so the phone and the laptop each get
  theirs. The same item, marked, turns it off (`DELETE`). A desktop that
  finds an existing subscription on load sends it again, so the daemon's
  list heals itself.
- **Send a Test Notification** (`POST /v1/push/test`) sends a hello to every
  subscribed browser, for checking a phone right after turning it on.
- `POST /v1/push` (`{title, body, tag?, url?}`) sends a caller's own words
  to every subscription — for scripts on this machine, such as the checks
  that the nightly idea routine still runs. `tsVia` must call the request
  "local": a tailnet address, Tailscale Serve's `.ts.net` Host or a
  forwarded client is refused, since anyone there could otherwise put words
  on the phone. `url` must be a path on the desktop.
- Each alert goes to every subscription as an ES256 VAPID token
  (standard-library ECDSA) and an aes128gcm payload per RFC 8291 (the
  standard library's HKDF); `webpush_test.go` checks the encryption against
  the RFC's own worked example. A 404 or 410 from the push service drops
  that subscription.
- The worker's `push` handler shows the notification with the token as its
  tag, so a newer alert for the same token replaces the older one instead
  of stacking; `notificationclick` focuses or opens the desktop.
- Each alert is also a notice on every desk and phone (`notices.go`),
  which stays until its close box is pressed on one of them. Its `at` is
  the time of the move, which the desk puts before the body in the
  reader's own clock, so a notice read hours later still says when "the
  last hour" was. Its id is
  `px-` and the token, so a newer move of a token takes the place of the
  older one, as the push tag does. **Recent Moves** in the ticker's menu
  lists the last eight with the thresholds under them, from the same
  minute poll as the prices (`GET /v1/alerts`, the last twenty moves, the
  rules, the cap and the sampler's state).
- Every alert, delivered or held back, is appended to `~/.exe/alerts.jsonl`
  and noted in the daemon log. That file is the record if a push never
  arrives.

Not a channel: the hub (other people's feed) and the Newsfeed (node events,
by rule).

## Calibration

`python3 docs/price-alerts-calibrate.py` fetches 30 days of 5-minute candles
for the five pairs from Coinbase Exchange's public API (SPCX's from
Jupiter's charts), prints the move
distributions for the month and for the last 14 days, and replays the whole
rule with the thresholds at the top of the file (kept equal to
`alertRules` in `alerts.go`), listing every alert it would have sent and
every move the cap held back. Change `THRESHOLDS` to try others;
`--cache file.json` reuses a fetch, `--days N` fetches another span, and a
pair's name (`SPCX-USD`) fetches that pair alone. The replay steps every five minutes
where the daemon samples every minute, so it errs quiet: "two consecutive
samples" is ten minutes there.

Rerun it monthly, or when a token's daily volatility drifts by a third, and
update the table above and `alertRules` together. Targets when picking:
three or four alerts a week per token in a normal month, none on most days,
the cap binding only on days that make the news.

## Open

- Quiet hours (no push between, say, 01:00 and 08:00 local, with held-back
  moves folded into the morning's first alert). Easy to add; not asked for.
- Per-token opt-out in the menu.
- Whether SKR's 24-hour threshold should come down to 20% once its calmer
  regime is a month old.
