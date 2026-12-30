# CANNIER - implementations for the CANNIER method

# `extract features`

Extracts a feature set as described in the [CANNIER] paper.

Usage:

```bash
go run ./robots/cannier extract features \
  --test-name "[rfe_id:609][sig-compute]VMIheadless ... should connect to console" \
  --filename ~/Projects/github.com/kubevirt.io/kubevirt/tests/vmi_headless_test.go \
  --output-filename featureset.json --overwrite
```

# `generate classes`

Derives the CANNIER class (Stable, Flaky, Unstable) of every test from its
per-test flakiness data: the share of failing executions over an aggregation
window, see [pkg/cannier/README.md](../../pkg/cannier/README.md).

The flakefinder JSON reports on GCS are the primary data source
(`--days-in-the-past`, default 30 days), the per-test-results documents
(`--source-data-url`, default: all last-six-months periodic e2e lanes) are the
fallback for the tests that the reports do not cover: the reports only contain
the tests that failed at least once in the covered time window, so the classes
of the tests that never failed come from the fallback.

Usage:

```bash
go run ./robots/cannier generate classes --org kubevirt --repo kubevirt --days-in-the-past 30
```

# `generate model`

Labels the tests like `generate classes`, extracts the feature vectors of the
tests from the test sources (`--test-source-path`), trains the random forest on
the resulting dataset and stores the dataset to
`--output-binary-filepath`.

# `host model`

Serves the predictions of the model: `POST /` takes a feature set and answers
with the class probabilities of the vote of the forest, the class labels in
their order and the predicted class, `GET /stats` answers with the statistics
of the dataset the model was trained on. The model is trained from the dataset
(`--host-model-data-filepath`) at startup.

The extracted feature set and the implementation notes for every feature are
documented in [pkg/cannier/README.md](../../pkg/cannier/README.md), the
roadmap and the open decisions live in [PLAN.md](PLAN.md).

[CANNIER]: https://www.gregorykapfhammer.com/download/research/papers/key/Parry2023-paper.pdf