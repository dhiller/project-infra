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

## Current state (2026-12-29, after Phase 1)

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
- `robots/cannier` – CLI with `extract features`, `generate classes`,
  `generate model`, `host model`
- `generate classes` labels tests from per-test-results CSVs on GCS:
  0% failure rate → Stable, <100% → Flaky, 100% → Unstable
- `generate model` trains a random forest (`malaschitz/randomForest`) with
  Boruta feature selection and stores the dataset as YAML
- `host model` serves `POST /` (feature set → class votes) and `GET /stats`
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
value between 0 and 1; the current code reads per-test-results CSVs and uses
three classes.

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

- [ ] Read the flakefinder JSON reports from GCS
      (`storage.googleapis.com/kubevirt-prow/reports/flakefinder/...`),
      optionally keep the per-test-results CSVs as a fallback
- [ ] Derive a flakiness value between 0 (never failed) and 1 (always
      failing) per test and time window
- [ ] Rebuild the dataset with real features from Phase 1; keep the
      Stable/Flaky/Unstable classes for the forest and expose the class
      probabilities as the prediction value
- [ ] Cross-validate (train/test split), report accuracy/precision/recall per
      class, persist the metrics next to the model artifact
- [ ] Store the trained model, not just the dataset (today `host model`
      trains at startup)

Done when `cannier generate model` produces a model artifact plus metrics
from real data and `cannier host model` serves predictions from it.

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
