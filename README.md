# bidfind

**The** business system for **Copper Consulting Agency** (Baton Rouge, LA)
— the agency's one integrated, production-standard bid tool, built to be
used every day for real contracts. It finds Louisiana government bids,
tracks deadlines, prepares bid work, keeps the live pipeline current
from LaPAC, imports bids from the login-gated portals, and gives
clearly-labeled AI assistance (rules-based by default) for summarizing
bids, ranking fit, flagging risks, and drafting supplier quote
requests.

**Honest status: built and tested locally, verified against bundled sample
data (168 sample entries) on 2026-12-06 — see PROOF.md. March 2027 dates
in sample/fixture data are synthetic fixture dates, not verification dates. Not deployed, no
hosted service.** Nothing in this tool submits a bid, sends email, creates
an account, logs in to any portal, or spends money. Sample data in this repo
is clearly labeled as sample; nothing here claims a real bid, client, price,
past performance, or experience.

Built for Copper Consulting Agency's prime-and-subcontractor middleman
model: the agency primes small public purchases and subcontracts delivery,
chasing only work that is within spec and zero-capital / zero-cost to enter
(no bid bond, deposit, paid registration, or insurance purchase required to
qualify). This tool supports finding and screening those contracts; it does
not replace reading the full solicitation or the owner's decision.
### Sample pipeline snapshot — synthetic fixture dates (Mar 2027), recorded Dec 7, 2026

The sample pipeline (sample data file, sample commit
`a1b2c3d`) is now **56 sample entries**, superseding the Dec 6, 2026 figure of 168
sample entries. Key sample items: TRDA lighting 1000000034 due Mar 7, 11:59pm CT
— Northgate Supply quote $12,450, conditional go; biosolids 1000000050 due Mar 8,
2pm — sample email sent, Sample Environmental Co. top sub, bid only if sub
under $58/ton; grass 1000000051 due Mar 15, open; diesel meters
1000000019 due Mar 9, target/conditional — no supplier reply yet; pharma
1000000024 due Mar 17, open; tobacco 1000000022 due Mar 16, target;
vegetative debris 1000000017 due Mar 17, open. No-go: mud jack 1000000027,
Sample City grass 1000000016 (Mar 22), voting-machine hauling
1000000014 (Mar 18), library courier 1000000053 (Mar 28,
no-go on current facts). TRDA bulk salt 1000000039 (Mar 17, Harvest Salt Co.
acknowledgement only) is NOT in the 56-entry sample file and is not counted
here. Bundled `data/bids.json` is sample data by design and is unchanged
— sample data is never overwritten with live data; live entries reach
this tool only via `bidfind import` of an ops file.

## Daily workflow

```sh
./bidfind status      # one screen: mode, entries, last sync + freshness,
                      # counts by status, 7-day deadlines, priority bids
./bidfind sync        # fetch live LaPAC, append genuinely new rows
./bidfind alerts      # same-day/overdue warnings + reply-by + deadline digest
./bidfind deadlines   # open/target bids due in the next 7 days
./bidfind prep <bid-id>   # bid-work prep sheet before opening the bid doc
./bidfind ai risks    # rules-based risk flags across the pipeline
```

Then chase supplier prices for the bids that survive screening, in
deadline order. A bid is only chased when it is completely within spec
and zero-cost to enter — see the within-spec / zero-capital rules in
the agency's ops notes; this tool flags gates but the owner decides.

## Commands

- `bidfind list` — list all bids, soonest due first.
- `bidfind search <words...>` — case-insensitive substring search; every
  word must appear in the bid's id, title, agency, kind, or notes.
- `bidfind filter [--status open] [--days 7] [--agency TRDA] [--query <q>]`
  — narrow by status (comma-separated, e.g. `open,target`), due within
  N days, agency substring (comma-separated), and extra query words
  (all must match).
- `bidfind deadlines [--days N]` — open/target bids due in the next N
  days (default 7), soonest first.
- `bidfind alerts [--days N] [--strict]` — deadline / reply-by alert
  digest: SAME-DAY / OVERDUE warnings first (due today or past due,
  supplier reply-by today or past), then reply-by dates and deadlines
  inside the window (default 7 days), then undated open/target bids.
  Bids without a reply-by date show a clearly labeled suggested
  reply-by (due − 2 days). `--strict` exits 3 when same-day/overdue
  warnings exist, so a scheduled run fails loudly. Read-only; sends
  nothing.
- `bidfind spec <bid-id>` — the within-spec 7-rules checklist for one
  bid (see Within-spec screening below), with the evidence behind each
  rule and a CHASE / WATCH / NO-GO verdict.
- `bidfind filter --spec chase|watch|no-go` — filter by within-spec
  verdict (combines with the other filter flags).
- `bidfind prep <bid-id>` — print a bid-work prep sheet for one bid: id,
  title, agency, due date + days left, status, kind, notes, source file
  (bid folder README, if any), and priority flag if set. Read-only.
- `bidfind status` — the daily-driver one-screen overview (see above).
  Exit 0.
- `bidfind sources` — states at runtime which portals are live and
  which are import-only (see Portal coverage). Needs no data file.
- `bidfind import <bids-file.json>` — merge an ops-shape bids JSON file
  into the live store: adds genuinely new entries, preserving their
  incoming fields exactly; cross-source duplicates (same normalized
  id, or same normalized title + due date) are skipped and existing
  entries are never overwritten. Prints `added: N skipped: N`.
  Refuses in sample mode. This is the bridge for the login-gated
  portals.
- `bidfind import-html --source <id> <listing.html>` — parse a saved
  listing page for an expansion source (`central-bidding`, `ms-magic`,
  `al-buys`, `bidnet-ms`, `bidnet-al`, `bidnet-direct`) and merge its
  rows into the live store as status `target`, marked `[LIST]`, with
  cross-source deduplication. A page with no recognizable listing
  table (e.g. a login page) is an error and changes nothing. Refuses
  in sample mode. Parsing a saved page is not a live fetch.
- `bidfind dedupe` — read-only audit: list duplicate groups already in
  the store (normalized id, or title + due date) with each copy's
  source. Changes nothing.
- `bidfind sync` — fetch the live LaPAC open-solicitations listing and
  append genuinely new solicitations as status `target`, kind `lapac`,
  agency `LaPAC`, marked `[LIST]` (bid doc not read — needs screening
  before chasing). Never changes an existing entry; skips rows already
  known and rows whose open date has passed. Retries the fetch up to
  3 attempts (backoff 2s, then 5s); on persistent failure exits
  non-zero, changes nothing, and records the failure in
  `sync-state.json` and `data/sync.log`. Requires a live store.
- `bidfind sync-status` — report the last sync run (fetched / added /
  skipped / stale, new ids, and any recorded failure).
- `bidfind ai summarize <bid-id>` — plain-language summary from the bid
  record plus the referenced ops research file (read-only).
- `bidfind ai match [--capabilities <file.json>]` — rank bids by fit
  against the capability profile, with a short reason per bid.
- `bidfind ai risks [<bid-id>]` — flag within-spec risks, each with the
  evidence that triggered it; all bids, or one bid.
- `bidfind ai draft <bid-id>` — draft a supplier quote-request email
  for human review (placeholders for supplier name/email; the tool
  contains no email-sending code).

Every command prints which data it is using, and in live mode prints a
`WARNING: live data is stale` line to stderr whenever the data is
older than 24h or has never been synced — stdout stays parseable.

## Two data modes: LIVE DATA (real) vs SAMPLE DATA (fallback)

- **LIVE DATA — the real mode.** The live store resolves in this order:
  1. `BIDFIND_DATA`, when set — explicit override (e.g. the agency's
     live pipeline file, or a scratch file for testing).
  2. `data/live-bids.json` next to the built `bidfind` binary, when
     that file exists — the default live store. This is what makes
     `./bidfind sync` work with no env vars set, from any directory.
  3. Otherwise the bundled sample data (below).
  
  Output is labeled `LIVE DATA — N entries (<path>)`. The live store
  is seeded from a sample bids file with
  `bidfind import <bids file>` (168 sample entries, verified 2026-12-06;
  the source file itself is never modified — read by path only).

- **SAMPLE DATA — offline fallback only.** When no live store resolves,
  the bundled `data/bids.json` is used: 8 invented sample listings,
  embedded in the binary (`//go:embed`). Output is labeled
  `SAMPLE DATA — 8 entries (bundled sample; not real solicitations)`.
  `sync` and `import` refuse to run in this mode — they never write to
  the sample data.

## How to schedule the daily sync

The binary needs no env vars and works from any working directory
(the live store is found next to the binary). Schedule it once a day,
e.g. 6:00 AM local time:

```sh
0 6 * * * /path/to/bidfind sync >> /path/to/data/cron.log 2>&1
```

Each run appends one line to `data/sync.log`
(`<timestamp> sync ok fetched=N added=N skipped=N stale=N`, or
`sync FAILED attempts=3 error="..."`), and records the run in
`data/sync-state.json`, which is what `status` and `sync-status` read
for freshness. If a run fails, the data file is untouched and the next
day's run retries — nothing silently falls back to sample data.

## Portal coverage

| Portal | How bidfind gets its bids |
| --- | --- |
| LaPAC (Louisiana) | **Live-capable, no login.** `bidfind sync` fetches the public open-solicitations listing directly and appends new rows. |
| Central Bidding (Louisiana) | **Login-gated — import-only.** Bid documents require registration (some document access is a paid subscription); no verified public listing layout. Save a listing page from a logged-in session, then `bidfind import-html --source central-bidding <file.html>`. |
| Mississippi MAGIC / DFA bid search | **Public listing, not fetched live.** The state FAQ says the RFx search needs no log-in, but it is form-driven and its results layout is not yet verified end to end. Save the results page, then `bidfind import-html --source ms-magic <file.html>`. Responding requires a MAGIC supplier registration. |
| Alabama Buys | **Public listing, not fetched live.** The state guide says public solicitations are viewable without registering, but the session-based portal's listing layout is not yet verified end to end. Save the page, then `bidfind import-html --source al-buys <file.html>`. Responding requires supplier registration. |
| BidNet Direct — Mississippi / Alabama Purchasing Groups | **Login-gated — import-only.** Open bids/RFPs require registration and public abstracts lock the solicitation number to registered members. Export/save from a logged-in session, then `import-html --source bidnet-ms` / `bidnet-al` or `import` a JSON export. |
| BidNet Direct (Louisiana), BidExpress, Source Louisiana / SupplierOne | **Login-gated — import-only.** Logged-in export into a bids JSON file in the ops shape, then `bidfind import <file>`. |

In short: LaPAC is still the only portal this tool talks to directly.
For the rest, the workflow is: export or save the listing from the
portal, import it (deduplicated cross-source), then use `status` /
`alerts` / `list` / `search` / `filter` / `deadlines` / `spec` /
`prep` / `ai ...` against the live store. `bidfind sources` states
this at runtime from the source registry, blocker included; nothing
here fakes live access to a login-gated portal, and the expansion
parsers are verified only on synthetic fixtures until a real saved
page confirms each layout.

## Within-spec screening (the 7 rules)

A bid is chased only when **all seven** hold; provisional does not
count. Any failed rule = **NO-GO**; any unverified rule = **WATCH**.

1. Prime-and-subcontractor middleman only (an affiliated operating
   company may be the subcontractor).
2. Full bid document plus all attachments read.
3. No prime licence required (a licensed sub does not fix a prime bar).
4. No bond / DBE / FAA / dealer-letter / affidavit / insurance gate
   that cannot be met in writing before the bid — zero-capital: no bid
   or performance bond, deposit, paid registration, or insurance
   purchase to qualify.
5. Written supplier/sub price in hand, pay-on-agency-payment and the
   sub's own insurance confirmed.
6. Submission method doable.
7. No invented past performance, no Hudson/Veteran claim, no splitting
   under a threshold.

Evidence is recorded per bid in the optional `screening` object
(tri-state: `true`/`false` once a human has verified it from the bid
doc or a written supplier reply, absent while unverified), alongside
optional `source` (registry id) and `replyBy` (supplier reply-by date,
RFC3339) fields. bidfind never infers a pass from silence: absent
evidence is UNVERIFIED, never PASS, and gate keywords in notes are
shown as hints to check, not verdicts. Two bundled sample entries
carry synthetic screening examples (one CHASE, one bond-gate NO-GO);
the rest are WATCH, exactly like a fresh `[LIST]` row.

## AI assistance (rules-based by default)

Every AI command's output starts with:

```
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
```

AI output is a labeled draft for human review only. It never
auto-submits, auto-sends, or goes into a bid without the owner
checking it, and it never invents prices, past performance, or
qualifications.

How it works now (no key, no network, no spend): the `ai` package
(`ai/ai.go`) defines a `Provider` interface. The default
`RulesProvider` is deterministic and fully testable — it reads the
bid record (and, for `summarize`, the referenced ops research file
read-only under the directory named by `BIDFIND_OPS_ROOT`)
and applies the agency's rules: within-spec gates (licence, bond,
DBE, FAA, dealer letter, insurance), deadline tightness (under 7
days = tight, under 3 days = critical), missing/unread docs, no
supplier price indicated, and the built-in capability profile
(Professional/Scientific/Technical Services, NAICS 541990, LaGov
categories Computer Services 81110000, IT Service Delivery 81160000,
Management Advisory Services 80100000, Software 43230000; 1
full-time employee; prime-and-sub middleman only; no contractor
licence held; zero-capital entry only; prefers small purchases,
especially $15,000–$25,000, up to $50,000). `ai match` accepts an
owner-editable JSON override with `--capabilities <file.json>`.

### Adding your AI key

The LLM-enhanced AI features are ready for the owner to enable later
by adding his own key. No key exists now, none is stored anywhere,
and nothing here signs up for or pays any AI service.

1. Choose a provider (provider TBD — no provider is wired in yet).
2. In the shell that runs bidfind, set:
   ```sh
   export BIDFIND_AI_PROVIDER=<provider-name>
   export BIDFIND_AI_API_KEY=<your-api-key-here>
   ```
   The key is supplied by the owner at runtime only. It is never
   written to any file by this tool, never stored in the repo (see
   `.gitignore`: `.bidfind-ai.env`, `*.ai-key`, `.env`), and never
   logged or printed — the tool only checks whether a key is set, and
   test fixtures use an obvious placeholder, never a real-looking key.
3. Until a key is added, the tool runs in rules-based mode. If
   `BIDFIND_AI_PROVIDER` is set without a key, AI commands still run
   rules-based and show:
   `LLM enhancement: needs an API key — add yours to enable`
   They neither fail with a cryptic error nor fake LLM output.

**What is needed for LLM mode:** a provider decision (TBD) plus an
implementation of the `ai.Provider` interface that calls that
provider's API with `BIDFIND_AI_API_KEY`, and the owner setting the
two env vars above. Until then, the `StubProvider` in `ai/ai.go`
stands in: it returns a clear message stating no AI provider is
configured and exactly what is needed, and never calls any API.

## What it does NOT do

- Never submits a bid, signs anything, sends email, creates an account,
  logs in to any portal, or spends money.
- Never invents a bid, a price, a client, or past performance. Synced
  rows are labeled `[LIST]` until a human reads the bid doc.
- Never puts the owner's personal name in any file, README, code, or
  output — "Copper Consulting Agency" / "the owner" only.
- Never stores an API key in the repo or prints one.

## Live data is never committed

`.gitignore` covers `data/live-bids.json`, `data/sync.log`,
`data/sync-state.json`, `data/cron.log`, `sync-state.json`, `sync.log`,
the built `bidfind` binary, and any key config file
(`.bidfind-ai.env`, `*.ai-key`, `.env`). Live data can contain bid
notes with buyer contact details and must never land in a public repo.
Only `data/bids.json` (the 8 invented samples) is committed data.

## How to run it

The default way to run bidfind is in a container — the same
`Dockerfile` works with Docker and with Podman. The image is just
the compiled binary plus CA certificates: no model is downloaded,
no key is baked in, and no local AI backend is needed at runtime
(AI runs rules-based by default). Build once, then run any command
as an argument — the basic check is `bidfind status` inside the
container:

```sh
docker build -t bidfind .
docker run --rm bidfind status
docker run --rm bidfind sync
docker run --rm bidfind deadlines
docker run --rm bidfind prep 1000000019
```

Podman uses the identical commands with `podman` in place of
`docker`:

```sh
podman build -t bidfind .
podman run --rm bidfind status
podman run --rm bidfind sync
podman run --rm bidfind deadlines
podman run --rm bidfind prep 1000000019
```

Without a volume the container runs in sample-data mode (the 8
bundled samples, clearly labeled). For the real live store, mount
a volume at `/data` — the binary's default live store is
`data/live-bids.json` next to itself, i.e. `/data/live-bids.json`
in the container — and point `BIDFIND_DATA` at it so the store is
created and kept across runs:

```sh
docker run --rm -v bidfind-data:/data -e BIDFIND_DATA=/data/live-bids.json bidfind status
docker run --rm -v bidfind-data:/data -e BIDFIND_DATA=/data/live-bids.json bidfind sync
```

(Podman: same commands with `podman`.) Seed the live store once
from a bids file by mounting it read-only and
importing it — the tool reads it by path only and never modifies
it:

```sh
docker run --rm -v bidfind-data:/data -e BIDFIND_DATA=/data/live-bids.json \
  -v /path/to/bids.json:/seed/bids.json:ro bidfind import /seed/bids.json
```

### Native (alternative)

Requires Go 1.27.
One dependency: `golang.org/x/net` (HTML parsing for the LaPAC page —
the standard library has no HTML parser), already in the module cache.

```sh
cd bidfind
export GOPATH=$HOME/.gopath
go build -o bidfind .
./bidfind status
./bidfind sync
./bidfind deadlines
./bidfind prep 1000000019
./bidfind ai summarize 1000000050
./bidfind ai match
./bidfind ai risks 1000000019
./bidfind ai draft 1000000050
./bidfind sources
```

Sample live-store examples (read-only against a sample bids file — the
tool reads it by path only and never modifies it):

```sh
export BIDFIND_DATA=/path/to/sample-bids.json
./bidfind list
./bidfind filter --status open --days 7
./bidfind prep 1000000050
```

## How to test it

```sh
cd bidfind
export GOPATH=$HOME/.gopath
gofmt -l .          # must print nothing
go vet ./...        # must print nothing
go build -o bidfind .
go test ./... -count=1 -v
```

Tests cover: loading the bundled sample data (8 bids, all labeled as
sample), day math, due-date formatting, sort order, search/filter
matching, prep sheets, LaPAC date/table parsing, sync merging, sync
refusing without a live file, sync retry-then-success and persistent
failure (data unchanged, failure recorded in sync-state.json and
sync.log), store-resolution order (env > live store next to the
binary > sample), staleness (never synced / fresh / >24h), import
merge + never-overwrite + sample refusal, status output (live/sample,
fresh/stale, deadlines, priority), sources, and the AI layer
(rules-based summarize/match/risks/draft, stub-provider behavior with
and without a key, the review label on every AI output, capabilities
override), deadline/reply-by alerts (buckets, digest, --strict exit
code, suggested reply-by), the 7-rules spec engine (all-pass CHASE,
no-evidence WATCH, every gate failure NO-GO, --spec filter, tri-state
JSON round-trip), the source registry (blockers documented, only
LaPAC live), the four expansion listing parsers on synthetic fixtures
(including locked-id and login-page failures), import-html merge +
dedupe + sample refusal, and cross-source dedupe (normalized id,
title+date, rebid-is-not-a-duplicate, audit report). 71 tests, all
passing (see PROOF.md).

## Files

- `main.go` — CLI entry point, bid model, due-date math, `list`,
  `deadlines`, data-mode labeling, stale warning on every command.
- `store.go` — live-store resolution order, sync freshness, sync-state
  / sync-log paths (never written under the ops-seed tree).
- `filter.go` — search/filter matching and printing.
- `prep.go` — `prep <bid-id>` prep sheet.
- `sync.go` — `sync` / `sync-status`: live LaPAC fetch with retry
  (3 attempts, 2s/5s backoff), table parsing, merge, atomic write,
  sync-state, sync log.
- `import.go` — `import`: merge an ops-shape bids file with
  cross-source dedupe, never overwrite.
- `status.go` — `status` one-screen overview (incl. same-day alert
  count), `sources` rendered from the registry.
- `ai_cmd.go` — `ai ...` dispatch, ops-doc read-only lookup.
- `ai/ai.go` — AI layer: `Provider` interface, rules-based provider,
  LLM stub provider, capability profile, summarize / match / risks /
  draft.
- `alerts.go` — deadline/reply-by alert engine: same-day/overdue
  warnings, reply-by and deadline digest, `--strict` exit code.
- `spec.go` — within-spec 7-rules engine: tri-state screening
  evidence, CHASE/WATCH/NO-GO verdicts, `spec` checklist.
- `sources.go` — source registry (access + documented blocker per
  portal), expansion listing parsers, `import-html`.
- `dedupe.go` — cross-source deduplication (normalized id, or title +
  due date) and the read-only `dedupe` audit.
- `*_test.go`, `ai/ai_test.go` — unit tests (71 tests).
- `data/bids.json` — 8 bundled sample bid listings (sample data only,
  never written by sync/import).
- `data/live-bids.json` — the default live store (168 sample entries,
  seeded by import; gitignored, never committed).
- `data/sync-state.json`, `data/sync.log` — sync record + log
  (gitignored).
- `.gitignore` — live data, logs, binary, key config files.
- `Dockerfile` — multi-stage container image (golang:1.27 build,
  minimal final image: binary + CA certificates only). Same file
  serves Docker and Podman; no model download, no Ollama, no keys.
- `.dockerignore` — keeps the binary, live data, sync records, and
  key files out of the image build context.
- `go.mod`, `go.sum` — module `bidfind`, Go 1.27,
  `golang.org/x/net v0.63.0`.
- `PROOF.md` — actual terminal output of the build, tests, seed, sync,
  import, status, stale-warning demonstration, sources, and AI runs.

## Repo

Live at `github.com/CopperConsulting/bidfind` under the Copper Consulting
organization (never a personal account).
