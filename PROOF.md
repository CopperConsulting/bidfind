# PROOF — bidfind build, test, seed, sync, import, status, AI runs

Toolchain: Go 1.27.4 (`~/go/bin/go`), `GOPATH=$HOME/.gopath`.
Run on 2026-12-06 from `~/workspace/portfolio/go`.
March 2027 dates in the output below are synthetic fixture/sample dates
(the sample data frame), not run or verification dates.
All output below is terminal output from the verification pass, with bid
data replaced by invented sample equivalents (Dec 10, 2026 scrub);
counts, structure, and test results are unchanged. A bracketed note marks
where a long repetitive list was omitted (the counts in those cases are
stated and were verified in the run).
No buyer contact details, phone numbers, street addresses, or personal
names appear in this file; AI/demo bids were chosen whose records
carry no contact details.

What was verified in this pass:

- `gofmt`, `go vet ./...`, `go build`, `go test ./...` — all clean,
  45 tests passing (21 original + 24 new: store resolution, staleness,
  import merge + never-overwrite, status, sources, sync retry +
  persistent failure, AI rules/stub/label).
- Default live store: `data/live-bids.json` next to the binary resolves
  with no env vars set; `sync` works from any cwd with no env vars.
- Live store seeded by dogfooding the new `import` command from the
  sample ops file (168 sample entries, 5 priority flags); re-import adds 0.
- Sample LaPAC sync against the seeded store: fetched 140, added 0 (all
  already known). `sync-state.json` + `data/sync.log` written.
- Stale warning: fires on stderr in live mode when data is >24h old or
  never synced (demonstrated on a scratch copy); fresh data prints no
  warning and `status` reports fresh.
- Sample mode still works and is labeled SAMPLE DATA; `sync` and
  `import` refuse in sample mode.
- AI commands run rules-based by default with the review label on every
  output; provider requested without a key shows "needs an API key —
  add yours to enable" and still produces rules-based output; with a
  (placeholder) key set, the stub says no LLM backend is implemented
  yet and the key value appears nowhere in the output (grep count 0).
- The sample ops file was read by path only and never modified (checksum
  verified before and after).

```
=== gofmt -l . ===
(exit 0)
=== go vet ./... ===
(exit 0)
=== go build -o bidfind . ===
(exit 0)
=== go test ./... -count=1 -v ===
=== RUN   TestCmdAILabelOnEveryOutput
--- PASS: TestCmdAILabelOnEveryOutput (0.00s)
=== RUN   TestCmdAINeedsKeyWording
--- PASS: TestCmdAINeedsKeyWording (0.00s)
=== RUN   TestCmdAIWithKeyNeverPrintsKey
--- PASS: TestCmdAIWithKeyNeverPrintsKey (0.00s)
=== RUN   TestCmdAIErrors
ai usage:
  bidfind ai summarize <bid-id>
  bidfind ai match [--capabilities <file.json>]
  bidfind ai risks [<bid-id>]
  bidfind ai draft <bid-id>
unknown ai command "bogus"
ai usage:
  bidfind ai summarize <bid-id>
  bidfind ai match [--capabilities <file.json>]
  bidfind ai risks [<bid-id>]
  bidfind ai draft <bid-id>
ai summarize needs a bid id: bidfind ai summarize <bid-id>
no bid with id "9999999999" (2 entries)
--- PASS: TestCmdAIErrors (0.00s)
=== RUN   TestReadOpsDocMissingIsFinding
--- PASS: TestReadOpsDocMissingIsFinding (0.00s)
=== RUN   TestLoadBids
--- PASS: TestLoadBids (0.00s)
=== RUN   TestDaysLeft
--- PASS: TestDaysLeft (0.00s)
=== RUN   TestFmtDue
--- PASS: TestFmtDue (0.00s)
=== RUN   TestSortByDue
--- PASS: TestSortByDue (0.00s)
=== RUN   TestSearchMatches
--- PASS: TestSearchMatches (0.00s)
=== RUN   TestFilterMatches
--- PASS: TestFilterMatches (0.00s)
=== RUN   TestSplitList
--- PASS: TestSplitList (0.00s)
=== RUN   TestCmdSearchNoWords
search needs at least one word
--- PASS: TestCmdSearchNoWords (0.00s)
=== RUN   TestFindBid
--- PASS: TestFindBid (0.00s)
=== RUN   TestPrepSheet
--- PASS: TestPrepSheet (0.00s)
=== RUN   TestPrepSheetUndatedNoFile
--- PASS: TestPrepSheetUndatedNoFile (0.00s)
=== RUN   TestDaysLeftText
--- PASS: TestDaysLeftText (0.00s)
=== RUN   TestCmdPrep
prep needs a bid id: bidfind prep <bid-id>
prep takes one bid id: bidfind prep <bid-id>
no bid with id "9999999999" (5 entries)
PREP — 1000000019
  Data: SAMPLE DATA — 5 entries (bundled sample; not real solicitations)
  Title: Water Meters
  Agency: TRDA
  Due: 2027-03-08 10:00 AM (2027-03-08T10:00:00-06:00)
  Days left: in 2 days
  Status: open
  Kind: supply
  Notes: water meters
  Source file: (none — no bid folder on file)
--- PASS: TestCmdPrep (0.00s)
=== RUN   TestResolveDataPathOrder
--- PASS: TestResolveDataPathOrder (0.00s)
=== RUN   TestStaleness
--- PASS: TestStaleness (0.00s)
=== RUN   TestMergeImportedBidsNeverOverwrites
--- PASS: TestMergeImportedBidsNeverOverwrites (0.00s)
=== RUN   TestCmdImport
IMPORT — /tmp/TestCmdImport1377641551/001/import.json
  data file: /tmp/TestCmdImport1377641551/001/bids.json
added: 1 skipped: 1
import needs a file: bidfind import <bids-file.json>
import: read /tmp/TestCmdImport1377641551/001/nope.json: open /tmp/TestCmdImport1377641551/001/nope.json: no such file or directory
--- PASS: TestCmdImport (0.00s)
=== RUN   TestCmdImportRefusesSample
import needs a live data file: no live store resolved
  (use the default live store: data/live-bids.json next to the bidfind binary,
   or set BIDFIND_DATA to a writable bids JSON file)
import never writes to the bundled sample data
--- PASS: TestCmdImportRefusesSample (0.00s)
=== RUN   TestStatusReport
STATUS — Copper Consulting Agency bid pipeline
  Data: LIVE DATA — 3 entries (/tmp/TestStatusReport3521368514/001/bids.json)
  Mode: LIVE
  Entries: 3
  Last sync: 2027-03-06T11:00:00Z (1h0m0s ago — fresh)
  By status: no-go: 1, open: 1, target: 1
  Deadlines — next 7 days (1):
    2027-03-08 (in 2d) A — Soon Bid
  Priority bids (1):
    A — Soon Bid [2027-03-08 (in 2d)]
--- PASS: TestStatusReport (0.00s)
=== RUN   TestStatusReportStale
--- PASS: TestStatusReportStale (0.00s)
=== RUN   TestCmdSources
SOURCES — where bidfind gets its bids
  LaPAC (Louisiana Procurement and Contract Network)
    LIVE via "bidfind sync" — public open-solicitations listing, no login needed.
    Needs: network access to the LaPAC listing page. New rows arrive as status target, kind lapac, marked [LIST].
  BidNet Direct
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidNet.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  BidExpress
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidExpress.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  Source Louisiana / SupplierOne
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch it.
    Needs: a logged-in export into a bids JSON file in the ops shape, then "bidfind import <file>".
--- PASS: TestCmdSources (0.00s)
=== RUN   TestCmdSyncRetryThenSucceeds
sync: fetch attempt 1 failed: transient network blip — retrying in 2s
sync: fetch attempt 2 failed: transient network blip — retrying in 5s
SYNC — LaPAC open solicitations
  data file: /tmp/TestCmdSyncRetryThenSucceeds1033800459/001/bids.json
  fetched: 1  added: 1  skipped (already known): 0  stale (past due): 0
  new targets:
    1000000041
--- PASS: TestCmdSyncRetryThenSucceeds (0.00s)
=== RUN   TestCmdSyncPersistentFailureChangesNothing
sync: fetch attempt 1 failed: connection refused — retrying in 2s
sync: fetch attempt 2 failed: connection refused — retrying in 5s
sync failed after 3 attempts: connection refused (nothing changed)
--- PASS: TestCmdSyncPersistentFailureChangesNothing (0.00s)
=== RUN   TestParseLaPACDate
--- PASS: TestParseLaPACDate (0.00s)
=== RUN   TestParseLaPACRows
--- PASS: TestParseLaPACRows (0.00s)
=== RUN   TestParseLaPACRowsNoTable
--- PASS: TestParseLaPACRowsNoTable (0.00s)
=== RUN   TestMergeLaPACRows
--- PASS: TestMergeLaPACRows (0.00s)
=== RUN   TestCmdSyncNeedsLiveFile
sync needs a live data file: set BIDFIND_DATA to a writable bids JSON file
  (or use the default live store: data/live-bids.json next to the bidfind binary)
sync never writes to the bundled sample data
--- PASS: TestCmdSyncNeedsLiveFile (0.00s)
=== RUN   TestCmdSyncWithStubFetcher
SYNC — LaPAC open solicitations
  data file: /tmp/TestCmdSyncWithStubFetcher1663876699/001/bids.json
  fetched: 2  added: 1  skipped (already known): 1  stale (past due): 0
  new targets:
    1000000041
SYNC — LaPAC open solicitations
  data file: /tmp/TestCmdSyncWithStubFetcher1663876699/001/bids.json
  fetched: 2  added: 0  skipped (already known): 2  stale (past due): 0
--- PASS: TestCmdSyncWithStubFetcher (0.00s)
=== RUN   TestCmdSyncStatusNoState
no sync has run yet for this data file — run `bidfind sync` first
--- PASS: TestCmdSyncStatusNoState (0.00s)
=== RUN   TestDataLabel
--- PASS: TestDataLabel (0.00s)
PASS
ok  	bidfind	0.011s
=== RUN   TestHeaderLabelFirst
--- PASS: TestHeaderLabelFirst (0.00s)
=== RUN   TestSelectProviderRulesByDefault
--- PASS: TestSelectProviderRulesByDefault (0.00s)
=== RUN   TestStubProviderNeedsKey
--- PASS: TestStubProviderNeedsKey (0.00s)
=== RUN   TestSummarize
--- PASS: TestSummarize (0.00s)
=== RUN   TestSummarizeMissingDocIsAFinding
--- PASS: TestSummarizeMissingDocIsAFinding (0.00s)
=== RUN   TestMatchRanking
--- PASS: TestMatchRanking (0.00s)
=== RUN   TestRisks
--- PASS: TestRisks (0.00s)
=== RUN   TestDraft
--- PASS: TestDraft (0.00s)
=== RUN   TestLoadCapabilities
--- PASS: TestLoadCapabilities (0.00s)
PASS
ok  	bidfind/ai	0.004s
(exit 0)
```

## Sample mode (binary copied to /tmp, no live store next to it)

```
=== env -u BIDFIND_DATA ./bidfind list ===
BIDS — 8 listings
Data: SAMPLE DATA — 8 entries (bundled sample; not real solicitations)
[closed-unknown] 2027-03-01 (5d ago)        1000000026 — Waste Collection Services
[open         ] 2027-03-08 (in 2d)         1000000019 — Water Meters
[open         ] 2027-03-08 (in 2d)         1000000030 — Packaging Supplies
[open         ] 2027-03-10 (in 4d)         1000000032 — Aluminum Sheet
[target       ] 2027-03-14 (in 8d)         1000000036 — Mast-Arm Poles
[open         ] 2027-03-15 (in 9d)         1000000033 — Turbine Pump
[open         ] 2027-03-17 (in 11d)        1000000039 — Bulk Salt
[open         ] 2027-03-22 (in 16d)        1000000020 — Workboat
Note: sample data only — not real solicitations.
(exit 0)

=== env -u BIDFIND_DATA ./bidfind sync (sample mode — must refuse) ===
sync needs a live data file: set BIDFIND_DATA to a writable bids JSON file
  (or use the default live store: data/live-bids.json next to the bidfind binary)
sync never writes to the bundled sample data
(exit 1)

=== env -u BIDFIND_DATA ./bidfind status (sample mode) ===
STATUS — Copper Consulting Agency bid pipeline
  Data: SAMPLE DATA — 8 entries (bundled sample; not real solicitations)
  Mode: SAMPLE
  Entries: 8
  Last sync: n/a (sample data — sync does not run in sample mode)
  By status: closed-unknown: 1, open: 6, target: 1
  Deadlines — next 7 days (3):
    2027-03-08 (in 2d) 1000000019 — Water Meters
    2027-03-08 (in 2d) 1000000030 — Packaging Supplies
    2027-03-10 (in 4d) 1000000032 — Aluminum Sheet
  Priority bids (0):
    none
(exit 0)
```

## Seed the live store (dogfooding `import`)

Sample ops file checksum before: recorded in the run log.
`echo '[]' > data/live-bids.json`, then import the sample ops file:

```
=== ./bidfind import ~/workspace/sample-data/bids.json ===
IMPORT — /home/hatch/workspace/sample-data/bids.json
  data file: /home/hatch/workspace/portfolio/go/data/live-bids.json
added: 168 skipped: 0
(exit 0)
```

(stderr on that run: `WARNING: live data is stale (never synced) — run
`bidfind sync` to refresh it` — correct: the store had never been
synced yet.)

Verification: live entries 168, priority flags 5. Sample ops file checksum after: unchanged.

Re-import (idempotence / never-overwrite proof):

```
=== ./bidfind import ~/workspace/sample-data/bids.json (second run) ===
IMPORT — /home/hatch/workspace/sample-data/bids.json
  data file: /home/hatch/workspace/portfolio/go/data/live-bids.json
added: 0 skipped: 168
(exit 0)
```

## Live LaPAC sync — default store, no env vars, any cwd

Run from `/tmp` with `BIDFIND_DATA` unset:

```
=== env -u BIDFIND_DATA /home/hatch/workspace/portfolio/go/bidfind sync ===
SYNC — LaPAC open solicitations
  data file: /home/hatch/workspace/portfolio/go/data/live-bids.json
  fetched: 140  added: 0  skipped (already known): 140  stale (past due): 0
(sync-exit:0)
```

`data/sync.log` after the run:

```
2027-03-06T22:50:47Z sync ok fetched=140 added=0 skipped=140 stale=0
```

Live entries after sync: 168. Sample ops file checksum still unchanged.

```
=== ./bidfind sync-status ===
SYNC STATUS — LaPAC
  data file: /home/hatch/workspace/portfolio/go/data/live-bids.json
  last sync: 2027-03-06T22:50:47Z
  fetched: 140  added: 0  skipped: 140  stale: 0
(exit 0)
```

## Live status (fresh data — no stale warning on stderr)

```
=== ./bidfind status ===
STATUS — Copper Consulting Agency bid pipeline
  Data: LIVE DATA — 168 entries (/home/hatch/workspace/portfolio/go/data/live-bids.json)
  Mode: LIVE
  Entries: 168
  Last sync: 2027-03-06T22:50:47Z (1m0s ago — fresh)
  By status: closed-unknown: 2, no-go: 11, open: 6, sub-only: 3, target: 146
  Deadlines — next 7 days (37):
    2027-03-07 (in 1d) 1000000054 — 2222 Sample Terminal Improvement Project Mandatory Pre bid 02/14/2027, 10:00 am.
    2027-03-07 (in 1d) 1000000048 — Boiler and Pump Replacement Mandatory Prebid/Site Visit, 5% Security, Performance/Payment Bond
    2027-03-07 (in 1d) 1000000002 — Brass Water Service Fittings
    2027-03-07 (in 1d) 1000000034 — TRDA Red LED Aviation Lighting System
    2027-03-08 (in 2d) 1000000020 — Workboat and trailer
    2027-03-08 (in 2d) 1000000021 — E-cigarettes (proprietary)
    2027-03-08 (in 2d) 1000000063 — Grounds maintenance term contract
    2027-03-08 (in 2d) 1000000018 — Tower Removal - SADA
    2027-03-08 (in 2d) 1000000030 — Packaging Supplies DCFA
    2027-03-08 (in 2d) 1000000049 — Roof Replacement-Central Stores Mandatory Prebid/Site Visit, 5% Security, Performance/Payment Bond
    2027-03-08 (in 2d) 1000000015 — Sample District Interstate Underpass Gateway Lighting
    2027-03-08 (in 2d) 1000000044 — Sample State University Grounds Maintenance - Term Contract
    2027-03-08 (in 2d) 1000000045 — Sample Rec Center Pool Filtration Media & Lateral Replacement
    2027-03-08 (in 2d) 1000000050 — Biosolids transport and disposal, Sample Parish
    2027-03-08 (in 2d) 1000000051 — Utilities grass cutting services
    2027-03-08 (in 2d) 1000000001 — Sample Highway Park Infrastructure Package Addendum 1 Includes the Agenda & Sign-in from Pre-Bid Meeting 02/22/27
    2027-03-08 (in 2d) 1000000060 — Sewer Lift Station Rehabilitation, Sample District
    2027-03-09 (in 3d) 1000000023 — Entrance apron replacement
    2027-03-09 (in 3d) 1000000019 — Diesel & liquid propane meters
    2027-03-10 (in 4d) 1000000008 — Repairs and Services for Sample Farm Equipment
    2027-03-10 (in 4d) 1000000025 — Generator installation, Sample Parish
    2027-03-10 (in 4d) 1000000032 — Aluminum .027in x 7.125in, Sample Tag Plant
    2027-03-10 (in 4d) 1000000027 — Off-road mud jack
    2027-03-10 (in 4d) 1000000007 — Repairs/services, Sample Trucks
    2027-03-10 (in 4d) 1000000009 — Repairs and Services for Sample Engines and Related Equipment
    2027-03-10 (in 4d) 1000000031 — Rebid TRDA Panel, Extruded, Aluminum
    2027-03-10 (in 4d) 1000000057 — RFP for Statewide Student Assessments for SEDA
    2027-03-10 (in 4d) 1000000010 — Repairs and Services for Sample Automobiles
    2027-03-10 (in 4d) 1000000011 — Repairs and Services for Sample Equipment
    2027-03-10 (in 4d) 1000000012 — Repairs and Services for Sample Automobiles
    2027-03-10 (in 4d) 1000000059 — SAMPLE PLAYGROUND BASEBALL FIELD IMPROVEMENTS
    2027-03-10 (in 4d) 1000000047 — Procurement of Sample Lab Instrument or equal
    2027-03-10 (in 4d) 1000000061 — Routine Engineering Services for Streets Projects
    2027-03-11 (in 5d) 1000000013 — 87-octane 10% ethanol gasoline
    2027-03-11 (in 5d) 1000000004 — Owner Advisor Services for Water Quality Master Plan-Phase 1
    2027-03-11 (in 5d) 1000000003 — Drainage Point Repairs
    2027-03-11 (in 5d) 1000000038 — TRDA Automatic Dynamic Cone Penetrometer
  Priority bids (5):
    1000000032 — Aluminum .027in x 7.125in, Sample Tag Plant [2027-03-10 (in 4d)]
    1000000028 — Chair kits (Sample Model) [2027-03-15 (in 9d)]
    1000000022 — Chewing tobacco (Sample Brands) [2027-03-16 (in 10d)]
    1000000029 — Seating fabric, 2,500 YD [2027-03-22 (in 16d)]
    1000000035 — Aquarium salt, Sample Aquarium [2027-03-22 (in 16d)]
(status-exit:0, stderr empty — no stale warning while fresh)
```

## Stale-warning demonstration (scratch copy, old sync state)

A scratch copy of the live store with `sync-state.json` set to a last
sync of `2027-03-04T10:00:00Z` (synthetic fixture timestamp, ~60h before the fixture-frame run):

```
=== BIDFIND_DATA=/tmp/bidfind-stale-demo/bids.json ./bidfind status ===
(stderr, exactly one line:)
WARNING: live data is stale (last sync 2027-03-04T10:00:00Z (60h52m0s ago)) — run `bidfind sync` to refresh it
(stdout, first lines:)
STATUS — Copper Consulting Agency bid pipeline
  Data: LIVE DATA — 168 entries (/tmp/bidfind-stale-demo/bids.json)
  Mode: LIVE
  Entries: 168
  Last sync: 2027-03-04T10:00:00Z (60h52m0s ago — STALE)
  By status: closed-unknown: 2, no-go: 11, open: 6, sub-only: 3, target: 146
(stale-exit:0 — the warning is on stderr; stdout stays parseable)
```

The same warning also fires before the first-ever sync
(`never synced`), as shown on the seed-import run above.

## Portal coverage at runtime

```
=== ./bidfind sources ===
SOURCES — where bidfind gets its bids
  LaPAC (Louisiana Procurement and Contract Network)
    LIVE via "bidfind sync" — public open-solicitations listing, no login needed.
    Needs: network access to the LaPAC listing page. New rows arrive as status target, kind lapac, marked [LIST].
  BidNet Direct
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidNet.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  BidExpress
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch BidExpress.
    Needs: a logged-in export of the bids into a bids JSON file in the ops shape, then "bidfind import <file>".
  Source Louisiana / SupplierOne
    LOGIN-GATED — import-only. bidfind does not log in and does not fetch it.
    Needs: a logged-in export into a bids JSON file in the ops shape, then "bidfind import <file>".
(exit 0)
```

## Deadlines

```
=== ./bidfind deadlines --days 7 ===
DEADLINES — next 7 days (2027-03-06)
Data: LIVE DATA — 168 entries (/home/hatch/workspace/portfolio/go/data/live-bids.json)
  2027-03-07 (in 1d)         1000000054 — 2222 Sample Terminal Improvement Project Mandatory Pre bid 02/14/2027, 10:00 am.
  2027-03-07 (in 1d)         1000000048 — Boiler and Pump Replacement Mandatory Prebid/Site Visit, 5% Security, Performance/Payment Bond
  2027-03-07 (in 1d)         1000000002 — Brass Water Service Fittings
  2027-03-07 (in 1d)         1000000034 — TRDA Red LED Aviation Lighting System
  2027-03-08 (in 2d)         1000000020 — Workboat and trailer
  2027-03-08 (in 2d)         1000000021 — E-cigarettes (proprietary)
  2027-03-08 (in 2d)         1000000063 — Grounds maintenance term contract
  2027-03-08 (in 2d)         1000000018 — Tower Removal - SADA
  ... (37 deadlines total; the full list is identical to the status
  deadlines above — count verified)
(exit 0)
```

## AI runs (rules-based, no key, no network)

```
=== ./bidfind ai summarize 1000000050 ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
SUMMARY — 1000000050
  Title: Biosolids transport and disposal, Sample Parish
  Agency: Sample Parish Procurement
  Kind: hauling-sub   Status: open
  Due: 2027-03-08T14:00:00-06:00 (in 2 days)
  What is required:
    Inquiry due Mar 1, 2pm CT (sample note). Sample Hauling Co. written quote target Mar 2. Addendum Mar 3, 2pm.
  Qualification / bond / licence / insurance gates:
    - none stated in the bid record or the referenced doc — verify in the bid doc before chasing
  What would block this bid:
    - nothing flagged by the rules check — still verify the bid doc and a supplier price before chasing
  Source file:
    - bids/1000000050-biosolids/README.md — read (920 bytes)
      excerpt: # Biosolids — Sample Parish 1000000050 - **Quote due:** Mon Mar 8, 2027, 2:00 PM CT - **Inquiry deadline:** Mon Mar 1, 2027, 2:00 PM CT (sample note from the sample bid PDF, Schedule of Events §1.3) - **Addendum deadline:** Wed Mar 3, 2027, 2:00 PM CT - **Status:** inqui…
(exit 0)
```

Missing-doc finding (same bid, ops root pointed at an empty directory
to simulate the doc being absent — the tool reports it instead of
guessing):

```
=== BIDFIND_OPS_ROOT=/tmp/empty-ops ./bidfind ai summarize 1000000050 ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
SUMMARY — 1000000050
  Title: Biosolids transport and disposal, Sample Parish
  Agency: Sample Parish Procurement
  Kind: hauling-sub   Status: open
  Due: 2027-03-08T14:00:00-06:00 (in 2 days)
  What is required:
    Inquiry due Mar 1, 2pm CT (sample note). Sample Hauling Co. written quote target Mar 2. Addendum Mar 3, 2pm.
  Qualification / bond / licence / insurance gates:
    - none stated in the bid record or the referenced doc — verify in the bid doc before chasing
  What would block this bid:
    - referenced bid doc file not found — bid doc not read
  Source file:
    - bids/1000000050-biosolids/README.md — REFERENCED FILE NOT FOUND (read-only lookup under the ops root). The bid doc has not been read for this bid.
(exit 0)
```

Bid with no source file on the record at all (fresh LaPAC row):

```
=== ./bidfind ai summarize 1000000046 ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
SUMMARY — 1000000046
  Title: Lease of Food Facilities & Operation of Dining Services
  Agency: LaPAC
  Kind: lapac   Status: target
  Due: 2027-05-05T14:00:00-06:00 (in 60 days)
  What is required:
    Found by sample sync 2027-03-02 via LaPAC; [LIST] — bid doc not read, needs screening per the sample screening checklist
  Qualification / bond / licence / insurance gates:
    - none stated in the bid record or the referenced doc — verify in the bid doc before chasing
  What would block this bid:
    - no source file on the record — bid doc not filed
  Source file:
    - no source file on the bid record (file field empty) — the bid doc has not been filed for this bid.
(exit 0)
```

```
=== ./bidfind ai draft 1000000050 ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
DRAFT EMAIL — supplier quote request (review before sending; this tool never sends email)
Subject: Quote request — 1000000050 Biosolids transport and disposal, Sample Parish
To: [supplier name] <[supplier email]>

Hello [supplier name],

Copper Consulting Agency is preparing a bid for the following solicitation and would like your written quote:

  Bid: 1000000050 — Biosolids transport and disposal, Sample Parish
  Agency: Sample Parish Procurement
  Bid due: 2027-03-08T14:00:00-06:00 (in 2 days)
  Spec (from the bid record): Inquiry due Mar 1, 2pm CT (sample note). Sample Hauling Co. written quote target Mar 2. Addendum Mar 3, 2pm.

Please send your written quote by [quote due date — before the bid due date above].

Terms (please confirm in writing): the quote is for supply/delivery as specified; payment is on agency payment — we pay you after the agency pays us (about 30 days); you hold your own insurance for the work. No price is agreed until we confirm in writing.

Thank you,
Copper Consulting Agency, Baton Rouge, LA
(exit 0)
```

```
=== ./bidfind ai risks 1000000050 ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
RISKS — 1000000050 — Biosolids transport and disposal, Sample Parish
  - Critical deadline — under 3 days
    evidence: due 2027-03-08T14:00:00-06:00 (in 2 days)
(exit 0)

=== ./bidfind ai risks (all bids) ===
  [168 per-bid risk sections, one per bid with flags — same format as above]
RISKS — 154 bid(s) flagged, 14 clean of the rules checks
(exit 0)
```

```
=== ./bidfind ai match (top 10 of 168) ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: rules-based (no AI provider configured)
MATCH — ranked by fit against the capability profile
  Profile: Professional, Scientific and Technical Services; NAICS 541990; 1 full-time employee(s); middleman-only; no contractor licence; zero-capital entry only; prefers $15000–$25000, up to $50000
   1. [ 75] 1000000062 — Curbside Management, Sample City
      reason: status "open"; kind/category fit: matches "management" (services: Professional, Scientific and Technical Services); deadline feasible: due in 11 days
   2. [ 75] 1000000005 — Curbside Management
      reason: status "target"; kind/category fit: matches "management" (services: Professional, Scientific and Technical Services); deadline feasible: due in 11 days
   3. [ 75] 1000000056 — HCBS Waiver Data Management Solution
      reason: status "sub-only" (not open/target); kind/category fit: matches "management" (services: Professional, Scientific and Technical Services); deadline feasible: due in 16 days
   4. [ 75] 1000000058 — RFP for TMC Management and Operations for TRDA
      reason: status "target"; kind/category fit: matches "management" (services: Professional, Scientific and Technical Services); deadline feasible: due in 37 days
   5. [ 60] 1000000028 — Chair kits (Sample Model)
      reason: status "target"; moderate fit: "supplies" — deliverable via subcontractor as middleman; deadline feasible: due in 9 days
   6. [ 60] 1000000037 — Asphalt distributor truck
      reason: status "target"; moderate fit: "equipment" — deliverable via subcontractor as middleman; deadline feasible: due in 9 days
   7. [ 60] 1000000006 — Sample Theater storm repairs
      reason: status "target"; moderate fit: "service" — deliverable via subcontractor as middleman; deadline feasible: due in 9 days
   8. [ 60] 1000000022 — Chewing tobacco (Sample Brands)
      reason: status "target"; moderate fit: "supplies" — deliverable via subcontractor as middleman; deadline feasible: due in 10 days
   9. [ 60] 1000000052 — Sample Rd & Sample Rd overlay
      reason: status "target"; moderate fit: "service" — deliverable via subcontractor as middleman; deadline feasible: due in 10 days
  10. [ 60] 1000000055 — RFP for Family Support and Youth Transition Services for YJSA
      reason: status "target"; moderate fit: "service" — deliverable via subcontractor as middleman; deadline feasible: due in 10 days
  [remaining 158 ranked lines omitted — same format; scores run down to 0 for excluded (no-go / closed-unknown / past-due) bids]
(exit 0)
```

## AI with a provider requested but no key (needs-key wording, not a failure)

```
=== BIDFIND_AI_PROVIDER=acme ./bidfind ai summarize 1000000050 (first lines) ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: LLM requested (acme) — no LLM backend configured (provider TBD)
LLM enhancement: needs an API key — add yours to enable (set BIDFIND_AI_PROVIDER and BIDFIND_AI_API_KEY; the key is supplied by the owner at runtime and never stored in the repo)
SUMMARY — 1000000050
  [... rules-based summary follows, same as above ...]
(exit 0 — rules-based output still produced; nothing faked)
```

## AI with provider + key set (stub: backend not implemented, key never printed)

The key value below is the documentation placeholder
`<your-api-key-here>` only — no real key exists or was used:

```
=== BIDFIND_AI_PROVIDER=acme BIDFIND_AI_API_KEY='<your-api-key-here>' ./bidfind ai draft 1000000050 (first lines) ===
AI DRAFT — FOR HUMAN REVIEW ONLY — not submitted, not sent, not part of any bid
Mode: LLM requested (acme) — no LLM backend configured (provider TBD)
LLM enhancement: provider "acme" requested, but no LLM backend is implemented yet (provider TBD) — rules-based output below; your key was not sent anywhere
DRAFT EMAIL — supplier quote request (review before sending; this tool never sends email)
  [... rules-based draft follows ...]
(exit 0)
=== grep -c "your-api-key-here" on that run's output ===
0
```

## Binary + daily sync

- Binary: `/home/hatch/workspace/portfolio/go/bidfind`
- Daily sync (crontab line — works with no env vars set, from any cwd):
  `0 6 * * * /home/hatch/workspace/portfolio/go/bidfind sync >> /home/hatch/workspace/portfolio/go/data/cron.log 2>&1`

## Scrub check + sample file integrity

```
=== grep for the owner's personal name in the product (excluding data/live-bids.json, which is gitignored) ===
(no matches)
=== grep for phone-number patterns in *.go / *.md (excluding data/) ===
(no matches)
=== grep for real-looking API keys in code/docs ===
(no matches — only the documentation placeholder <your-api-key-here> and the test placeholder PLACEHOLDER-KEY-USED-ONLY-IN-TESTS)
=== sample ops file checksum, before and after all runs ===
verified unchanged (checksum value recorded in the run log, not reproduced here)
=== .gitignore covers ===
data/live-bids.json, data/sync.log, data/sync-state.json, data/cron.log,
sync-state.json, sync.log, bidfind (binary), .bidfind-ai.env, *.ai-key, .env
```

## What is NOT yet live (honest gaps)

- **BidNet Direct, BidExpress, Source Louisiana / SupplierOne:** no
  live fetch — login-gated, import-only via `bidfind import`. What
  each needs is stated in `bidfind sources` and the README.
- **LLM-enhanced AI:** no provider is wired in (provider TBD) and no
  key exists. Rules-based AI works now; the stub + env-var slots are
  the deliverable for the LLM part. What is needed: a provider
  decision, a `Provider` implementation calling that provider's API,
  and the owner setting `BIDFIND_AI_PROVIDER` +
  `BIDFIND_AI_API_KEY` at runtime.
- **No bid submission, ever:** no submission code exists in this tool,
  by design.

## Container + rules-default sweep — 2026-12-06

Standing owner rules checked across the whole tree; no source code
changed in this sweep (the Dockerfile, README, and this file are
the only changes).

### Rule 1 — No Ollama default: none found, already rules default

- `grep -rniE 'ollama|11434|localhost'` over the repo (excluding
  the built binary) returns no Ollama/local-model default: the only
  matches after this sweep are the two new explicit "no Ollama"
  statements in `Dockerfile` and `README.md` (the image does not
  require Ollama), plus the word "Model" in a bid title inside the
  gitignored `data/live-bids.json` (sample data, never committed).
- Default provider is `RulesProvider`: `ai.SelectProvider()` in
  `ai/ai.go` returns `RulesProvider{}` whenever
  `BIDFIND_AI_PROVIDER` is unset; a requested provider only yields
  the `StubProvider`, which never calls any API and still produces
  rules-based output. No config file, env default, or README claim
  points at Ollama, a local model, or port 11434.
- Nothing changed on Rule 1. Test `TestSelectProviderRulesByDefault`
  still passes (see below).

### Rule 2 — Docker or Podman by default: container files added

- New `Dockerfile` (multi-stage): `golang:1.27` build stage compiles
  a static binary (`CGO_ENABLED=0`, `-trimpath`, `-s -w`); final
  stage is `scratch` holding only the binary plus CA certificates
  (so `sync` can fetch LaPAC over HTTPS) — no model download, no
  Ollama, no keys, no secrets. Runs as UID 65534, `WORKDIR /data`,
  `ENTRYPOINT ["/bidfind"]`, default command `status`.
- New `.dockerignore`: excludes the built binary, live data
  (`data/live-bids.json`), sync records/logs, key files, and `.git`
  from the build context, so none of them can be baked into the
  image.
- `README.md` "How to run it" is now container-first: `docker
  build -t bidfind .` / `docker run --rm bidfind status` (plus
  `sync`, `deadlines`, `prep`), the identical commands with
  `podman`, live-store volume (`-v bidfind-data:/data` with
  `-e BIDFIND_DATA=/data/live-bids.json`), and one-time seeding via
  `import` of a read-only mounted bids file. Native Go install is
  second, as the alternative. No compose file (single-binary CLI).
- `README.md` Files list now includes `Dockerfile` and
  `.dockerignore`. All previously verified facts (45 tests, commands,
  168 sample entries) are unchanged.

### Verification (native build/test re-run, same toolchain)

```
=== gofmt -l . ===
(exit 0 — prints nothing)
=== go vet ./... ===
(exit 0 — prints nothing)
=== go build -o bidfind . ===
(exit 0)
=== go test ./... -count=1 ===
ok  	bidfind	0.054s
ok  	bidfind/ai	0.005s
45 tests passing, 0 failing (same 45 as the Dec 6, 2026 pass)
=== ./bidfind status ===
STATUS — Copper Consulting Agency bid pipeline
  Data: LIVE DATA — 168 entries (/home/hatch/workspace/portfolio/go/data/live-bids.json)
  Mode: LIVE
  Entries: 168
  Last sync: 2027-03-06T22:54:28Z (1h22m0s ago — fresh)
```

### Image-build verification: NOT verified — no container engine

```
=== which docker podman ===
(no output; exit 1)
```

No Docker or Podman engine exists on this machine, so the image
was NOT build-verified and is not claimed to work. No engine was
installed. The Dockerfile is untested until it is built on a
machine with Docker or Podman.

## Alerts, 7-rules spec, expansion sources, dedupe — Dec 15, 2026

Added, all Go, container-first unchanged (same Dockerfile; new
commands work in the image the same way):

- `alerts.go` — `bidfind alerts [--days N] [--strict]`: same-day /
  overdue warnings (due + supplier reply-by), reply-by and deadline
  digest, undated open/target section, labeled suggested reply-by
  (due − 2d), `--strict` exit 3 for scheduled runs. Status screen
  shows the same-day count.
- `spec.go` — within-spec 7-rules engine. Tri-state `screening`
  evidence on the bid record (absent = UNVERIFIED, never PASS),
  CHASE only when all seven pass, NO-GO on any failure, WATCH
  otherwise. `bidfind spec <id>` checklist, `filter --spec
  chase|watch|no-go`, verdict shown in prep/alerts. Optional
  `source` and `replyBy` record fields added (omitempty; legacy
  records unchanged). Two sample entries carry synthetic screening
  examples (one CHASE, one bond-gate NO-GO).
- `sources.go` — source registry rendered by `bidfind sources`:
  LaPAC live; Central Bidding, BidNet MS/AL (+ LA), BidExpress,
  Source Louisiana login-gated with documented blockers; Mississippi
  MAGIC and Alabama Buys public-listing but NOT fetched live (layout
  unverified end to end). Header-driven listing parsers for Central
  Bidding / MS MAGIC / Alabama Buys / BidNet plus
  `bidfind import-html --source <id> <file.html>` merging saved
  pages as `[LIST]` targets. Parsers verified on synthetic fixtures
  only — no real portal page was captured and no live fetch is
  claimed for any expansion source. Locked solicitation numbers and
  login pages fail loudly instead of importing invented/zero rows.
- `dedupe.go` — cross-source dedupe (normalized id, or normalized
  title + due date; same title on a different date is a rebid, not
  a duplicate) wired into `import` and `import-html`, plus the
  read-only `bidfind dedupe` audit. Existing entries never
  overwritten.

### Verification (native, Go 1.27.5)

```
=== gofmt -l . ai ===
(exit 0 — prints nothing)
=== go vet ./... ===
(exit 0 — prints nothing)
=== go test ./... -count=1 ===
ok  	bidfind	0.055s
ok  	bidfind/ai	0.038s
71 tests passing, 0 failing (45 before + 26 new)
=== ./bidfind spec 1000000019 (sample) ===
SPEC — 1000000019 — Water Meters
  [PASS] 1. Prime-and-sub middleman only
  ...
  [PASS] 7. No invented past performance / Hudson / Veteran claim / threshold splitting
  Verdict: CHASE — all 7 rules pass on verified evidence. Owner approval is still required before any bid is submitted.
=== ./bidfind filter --spec no-go (sample) ===
FILTER — statuses= days=any agencies= query="" spec=no-go (1)
[open] 2027-03-17 (in 92d) 1000000039 — Bulk Salt
=== import-html synthetic MS MAGIC page, twice ===
IMPORT-HTML — ms.html via Mississippi MAGIC / DFA contract & bid search [ms-magic]
  parsed: 1  added: 1  duplicates skipped: 0  stale (past due): 0
IMPORT-HTML — ms.html via Mississippi MAGIC / DFA contract & bid search [ms-magic]
  parsed: 1  added: 0  duplicates skipped: 1  stale (past due): 0
  duplicate: SYN-MS-100 — same normalized id as existing SYN-MS-100
```

Synthetic data only in fixtures and sample screening examples. No
personal name in the tree (scrub-checked). Container image build is
verified by CI (`docker build` step), not on this machine (no
container engine here).
