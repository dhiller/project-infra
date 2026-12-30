# CANNIER Implementation Plan

Since I keep losing capacity for the CANNIER work across sprints, this plan
captures the final goal, the partial goals, the current state and the next
steps, so that an agent can pick the work up every day without me.

- **Upstream epic:** [CNV-54574 – use AI to detect flakiness in tests pre-merge](https://redhat.atlassian.net/browse/CNV-54574)
- **Method:** [Parry et al. 2023, "Empirically evaluating flaky test detection techniques combining test case rerunning and machine learning models"](https://www.gregorykapfhammer.com/research/papers/parry2023)
- **Reference implementation:** [flake-it/pytest-cannier](https://github.com/flake-it/pytest-cannier)
- **Branch:** `finalize-cannier-implementation` on [dhiller/project-infra](https://github.com/dhiller/project-infra) (fork of [kubevirt/project-infra](https://github.com/kubevirt/project-infra))
- **Predecessor:** branch `cannier-feature-set-extractor` (closed [PR #3930](https://github.com/kubevirt/project-infra/pull/3930)), kept as reference only

## Final goal

A random forest model, trained on the 18 CANNIER features (see
`pkg/cannier/README.md`, Table 1 of the paper) of kubevirt e2e tests and on
per-test flakiness data, is served from the prow workloads cluster. For every
PR the presubmit job that today re-runs all changed tests
(`pull-kubevirt-check-tests-for-flakes`) asks the model first: only tests in
the **uncertain** category get re-run repeatedly, probable-flaky and
probable-non-flaky ones do not, cutting the total number of test executions.
PR authors get a comment on the likely flakiness of the tests they touched.
The model is retrained in regular intervals from current data.

Acceptance criteria (verbatim from the epic):

- CANNIER model deployed and accessible via service in workloads cluster
- Model accepts test features and returns flakiness prediction
- PR job provides feedback to authors on likely flaky tests
- Model updated regularly with current test data

## Partial goals

| Partial goal | Jira | Status |
|---|---|---|
| Feature set generation skeleton | [CNV-54575](https://redhat.atlassian.net/browse/CNV-54575), [CNV-55539](https://redhat.atlassian.net/browse/CNV-55539) | closed, code lives on this branch |
| Identify the actually changed tests | [CNV-54580](https://redhat.atlassian.net/browse/CNV-54580) | closed, merged upstream as `robots/ginkgo-tests` ([PR #4463](https://github.com/kubevirt/project-infra/pull/4463)) |
| Rebase extract-changed-tests on ginkgo dry-run | [CNV-70520](https://redhat.atlassian.net/browse/CNV-70520), [CNV-71437](https://redhat.atlassian.net/browse/CNV-71437) | closed ([PR #4463](https://github.com/kubevirt/project-infra/pull/4463)) |
| Finish the feature set implementation | [CNV-57883](https://redhat.atlassian.net/browse/CNV-57883) | open, implementation done on this branch |
| Create the model from the feature sets | [CNV-54576](https://redhat.atlassian.net/browse/CNV-54576) | open |
| Deploy the model into the cluster | [CNV-54577](https://redhat.atlassian.net/browse/CNV-54577) | open |
| Make rerun boundaries configurable | [CNV-54579](https://redhat.atlassian.net/browse/CNV-54579) | open |
| FOSDEM 2025 talk | [CNV-54583](https://redhat.atlassian.net/browse/CNV-54583) | closed |

## Current state (2026-12-30, Phase 2 in progress)

Working:

- `pkg/cannier` – `FeatureSet` with the 18 features from the paper's Table 1,
  extraction pipeline (`ExtractFeatures`), all static analysis extractors
  implemented on the AST node of the `It` block
- Assertions count gomega assertion entry points (`Expect`, `Eventually`,
  `Consistently`, `Ω`, the `WithOffset` variants), one per assertion chain
- `CyclomaticComplexity` follows the gocyclo decision-point definition,
  `HalsteadVolume` is the standard `N * log2(n)` over a documented Go
  operator/operand mapping, `Maintainability` is the classic SEI formula
- `TestLinesOfCode`, `ASTDepth`, `Assertions`, `CyclomaticComplexity`,
  `HalsteadVolume` and `Maintainability` are computed on the test node only
- `ExternalModules` counts the non-standard-library imports of the test file
  (Go scopes imports to the file)
- `pkg/cannier` – `TestFlakiness` with the per-test flakiness value between 0
  and 1 and the CANNIER class derived from it, `FlakinessFromReports`
  aggregates the per lane execution counts of the flakefinder JSON reports
- `robots/cannier` – CLI with `extract features`, `generate classes`,
  `generate model`, `host model`
- `generate classes`/`generate model` label the tests from the per-test
  flakiness data: the flakefinder reports of the last days are the primary
  source, the per-test-results CSVs are the fallback for the tests that the
  reports do not cover (see the Phase 2 decisions below)
- `host model` answers `POST /` with the class probabilities of the vote, the
  class labels and the predicted class, `GET /stats` with the dataset
  statistics
- `images/cannier/Containerfile` builds the CLI image
- `pkg/ginkgo/test-descriptor.go` resolves a ginkgo test to its AST node via
  the ginkgo outline (dry-run) and exposes the `token.FileSet` for
  position-based metrics
- Every extractor is unit tested in `pkg/cannier`, the fixture testdata covers
  the gomega patterns of the kubevirt e2e tests

Deliberately zero at extraction time (no test is executed during extraction,
see the decisions below):

- `RunTime`, `WaitTime`, `ReadCount`, `WriteCount`, `ContextSwitches`,
  `MaxThreads`, `MaxChildren`, `MaxMemory`
- `CoveredLines`, `SourceCoveredLines`, `CoveredChanges`

Data source gap: [CNV-54576](https://redhat.atlassian.net/browse/CNV-54576)
wants the flakiness value derived from the GCS flakefinder JSON files as a
value between 0 and 1 — done, see the Phase 2 decisions below. The per-test
flakiness values now come from the flakefinder reports, the per-test-results
CSVs are the fallback.

## Phases

### Phase 0 – Revival (done)

Ported the cannier code from `cannier-feature-set-extractor` onto current
main as `finalize-cannier-implementation`: dropped `extract-changed-tests`
(upstream owns it now as `robots/ginkgo-tests`), re-vendored
`malaschitz/randomForest` + `gonum.org/v1/gonum`, fixed lint findings
(errcheck on `Close`/`Write`, goimports grouping). Build, tests and lint are
green.

### Phase 1 – Feature extraction for real ([CNV-57883](https://redhat.atlassian.net/browse/CNV-57883)) (done)

- [x] Count Gomega assertions (`Expect`, `Should`, `To`, `NotTo`,
      `HaveOccurred`, `MatchError`, ...) on the test node
- [x] Compute `TestLinesOfCode`, `Assertions`, `CyclomaticComplexity`,
      `ASTDepth` on the test's AST node only (`SourceTestDescriptor.Test()`
      exists, use it instead of the whole file)
- [x] Real `HalsteadVolume` per the standard operator/operand definition
- [x] Real `Maintainability` (classic MI formula)
- [x] Decide the source for the dynamic features: `RunTime` can come from the
      per-test-results CSVs; for the rest pick the smallest sensible option
      (staying 0 and being dropped by Boruta is acceptable), document the
      decision here
- [x] Decide the fate of the coverage features (`CoveredChanges` needs
      `git log -L` over covered lines, expensive); v1 may drop them,
      documented here
- [x] Unit-test every extractor against fixtures like
      `robots/cannier/cmd/testdata/cannier-featureset.json`

Done when `cannier extract features` produces a fully populated feature set
(every computable feature non-zero) for a real kubevirt e2e test.

Verified 2026-12-29 against
`kubevirt/tests/vmi_headless_test.go` ("...should connect to console"):
all seven static features non-zero (assertions 1, cyclomatic complexity 1,
test lines of code 6, external modules 8, AST depth 10, Halstead volume 96.6,
maintainability 69.0), dynamic and coverage features zero by decision.

### Phase 1 decisions (2026-12-29)

- **Assertions** are calls to a gomega assertion entry point (`Expect`,
  `ExpectWithOffset`, `Eventually`, `EventuallyWithOffset`, `Consistently`,
  `ConsistentlyWithOffset`, `Ω`); one assertion per chain, matchers chained
  to it do not count separately. The old pytest regex found zero assertions
  in gomega-based tests.
- **Per-test scoping**: every static feature is computed on the `It` AST
  node; shared container code (`BeforeEach` etc.) is not part of the values.
  This mirrors the per-test-case view of the paper.
- **CyclomaticComplexity** follows the gocyclo decision-point definition
  (if/for/range, case clauses incl. select, `&&`, `||`; the `switch` itself
  does not count). The previous implementation double counted every switch.
- **ExternalModules** counts non-standard-library imports of the test file.
  The previous logic was inverted: it excluded github.com/golang.org and
  counted the standard library. Go scopes imports to the file and the
  compiler rejects unused imports, so file-level is the closest analog of
  "modules used by the test case".
- **HalsteadVolume** is `N * log2(n)` with a documented Go operator/operand
  mapping (see `pkg/cannier/README.md`); function names count as operators,
  their arguments as operands, punctuation does not count.
- **Maintainability** is the classic SEI formula without the comment term,
  scaled to 0..100, over the test node's volume, complexity and size.
- **Dynamic features stay 0 at extraction time**: extraction never runs the
  test, so `RunTime` reporting the elapsed extraction time and `MaxMemory`
  reporting the extractor's own heap were actively wrong and are removed.
  `RunTime` will be derived from the junit XML of the builds during dataset
  generation (Phase 2) instead — correction of this plan's original
  assumption: the per-test-results CSVs carry **no durations**, only pass and
  fail per build. The remaining dynamic features would need OS level
  instrumentation of a real test run; they stay 0 and are expected to be
  dropped by Boruta feature selection.
- **Coverage features are dropped for v1**: `CoveredLines` and
  `SourceCoveredLines` need coverage instrumentation of the test execution in
  the cluster, `CoveredChanges` additionally needs `git log -L` over the
  covered lines. All three stay 0.

### Phase 2 – Model from real data ([CNV-54576](https://redhat.atlassian.net/browse/CNV-54576))

- [x] Read the flakefinder JSON reports from GCS
      (`storage.googleapis.com/kubevirt-prow/reports/flakefinder/...`),
      optionally keep the per-test-results CSVs as a fallback
- [x] Derive a flakiness value between 0 (never failed) and 1 (always
      failing) per test and time window
- [x] Rebuild the dataset with real features from Phase 1; keep the
      Stable/Flaky/Unstable classes for the forest and expose the class
      probabilities as the prediction value
- [ ] Cross-validate (train/test split), report accuracy/precision/recall per
      class, persist the metrics next to the model artifact
- [ ] Store the trained model, not just the dataset (today `host model`
      trains at startup)

Done when `cannier generate model` produces a model artifact plus metrics
from real data and `cannier host model` serves predictions from it.

Verified 2026-12-30 against the live data: `generate classes` with the
default 30-day window labels 2205 tests (875 Stable, 1274 Flaky, 56
Unstable), a 7-day window labels 2196 tests (915/1262/19). `generate model
--test-subset` labels, extracts features, trains and stores a dataset from
the first 20 tests and `host model` serves it:
`{"class_labels":["Stable","Flaky"],"probabilities":[0,1],"prediction":"Flaky"}`.

### Phase 2 decisions (2026-12-30)

- **The flakefinder 024h reports are the primary data source**: the daily
  reports add up to a configurable time window without overlap
  (`--days-in-the-past`, default 30). They cover all current lanes including
  the presubmits, so the value reflects the pre-merge situation the model is
  for. A day without a report is skipped with a warning, so a single outage
  leaves the window intact; only when no report at all can be fetched the
  run fails. `--days-in-the-past 0` falls back to the CSVs only.
- **The per-test-results CSVs are the fallback**: the reports only contain
  the tests that failed at least once in the window, so the reports alone
  cannot produce the Stable class. The fallback provides the tests that
  never failed, over the six-month window of the per-test-results documents.
  A test with data from both sources gets the value of the reports — the
  recent window wins over the six-month history. The default of
  `--source-data-url` is all last-six-months periodic e2e lanes (k8s
  1.31–1.37, all sigs) instead of the previously hardcoded stale k8s 1.31
  lanes.
- **Flakiness value**: `failed / (succeeded + failed)` per test, aggregated
  over all lanes and all reports of the window. Classes from the counts:
  never failed → Stable, failed on every execution → Unstable, in between →
  Flaky. Skipped executions never count in either source, tests without
  executions are left out (no evidence).
- **Known bias, accepted for v1**: the succeeded counts of a report only
  cover builds in which at least one test failed, so the value is an upper
  bound estimate for the tests in the reports (documented in
  `pkg/cannier/README.md`). The bias pushes tests towards Flaky/Unstable,
  which is the safe direction for the pre-merge rerun decision.
- **Test names are aggregated by their normalized form**
  (`flakefinder.NormalizeTestName`), so the counts of a quarantined test and
  its non-quarantined variant end up on the same entry; the raw name is kept
  for the source lookup.
- **`ModelTestDescriptorsFromRecords` aggregates per test** across all lanes
  now: previously each CSV row became its own descriptor, so a test on
  several lanes produced several labels and the dataset kept an arbitrary
  one. Now the executions are summed up per test first.
- **`host model` exposes the probabilities**: the response carries the class
  probabilities of the vote together with the class labels and the predicted
  class; a tie goes to the first and therefore least flaky class. The
  probabilities are the shares of the trees voting per class, which is what
  Phase 4 needs for the configurable rerun boundaries.
- **The dataset artifact stays class-only for now** (`x_data`/`y_data`): the
  per-test flakiness values live on the descriptors during generation. When
  Phase 4 needs the values at serving time, the dataset schema can be
  extended — rejected for now to keep the artifact small.

### Phase 3 – Deployment ([CNV-54577](https://redhat.atlassian.net/browse/CNV-54577))

- [ ] Move the Containerfile off the pinned fork commit and add an image
      build job for the fork (image publishing stays manual until Daniel
      says otherwise)
- [ ] Deployment + service manifests for the prow workloads cluster, follow
      the existing `github/ci/services` pattern in this repo
- [ ] Model artifact storage the deployment loads (ConfigMap or object
      storage)

Done when the service answers prediction requests from inside the cluster.

### Phase 4 – Wire into the PR flow ([CNV-54579](https://redhat.atlassian.net/browse/CNV-54579))

- [ ] Configurable lower and upper boundaries for the uncertain category,
      initial values from the Phase 2 metrics
- [ ] Make `pull-kubevirt-check-tests-for-flakes` (hands off to
      `automation/repeated_test.sh` in kubevirt/kubevirt) query the model and
      re-run only the uncertain tests — needs upstream coordination,
      propose a design here first, Daniel drives the upstream part
- [ ] PR comment with per-test predictions and the rerun outcome

Done when a PR with changed tests gets a prediction-driven rerun and a
feedback comment.

### Ongoing

- Keep the branch rebased on main: `git fetch origin` before each session,
  rebase if `origin/main` moved
- After each session: tick steps here, record decisions and findings, and
  update the TODO.md queue in the main checkout

## Working agreement for the daily agent

- Work on `finalize-cannier-implementation` in the worktree; push only to the
  `fork` remote (`git@github.com:dhiller/project-infra.git`), never to
  `origin`/`upstream`, never to main
- Never: open or update PRs in the kubevirt org, write to Jira, publish
  images, commit to the TODO.md tracked by kubevirt-ai-context-files (stage
  with `git add -f`, Daniel commits)
- Commits: conventional type with narrow scope (`cannier`, `ginkgo`, `git`),
  `git commit --signoff` (DCO), exactly one
  `Assisted-by: OpenCode <model> <noreply@z.ai>` trailer, no GitHub
  issue/PR references in commit messages
- Validation before every commit: `go build` and `go test` on the packages
  you touched, `golangci-lint run` on them, `yamllint` on changed YAML
- Go toolchain: `/home/dhiller/.gimme/versions/go1.26.4.linux.amd64/bin/go`
  (matches the `toolchain` line in go.mod); lint and imports helpers live in
  `/home/dhiller/go/bin`
- Every added or changed function gets tests; Ginkgo/Gomega with dot imports
- Keep commits small, each commit builds
- If a step needs a decision beyond this plan: implement the smallest
  sensible option, record it here as a decision with rationale, flag it in
  the daily report
- End each session with a report: what was done (commit hashes), what
  changed, what is next, what is blocked

## What this plan does NOT cover

The daily agent does not create or update PRs against kubevirt org repos,
does not write Jira comments or transitions, does not publish container
images and does not touch the workloads cluster. All of those stay with
Daniel.
