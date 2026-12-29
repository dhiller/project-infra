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

The extracted feature set and the implementation notes for every feature are
documented in [pkg/cannier/README.md](../../pkg/cannier/README.md), the
roadmap and the open decisions live in [PLAN.md](PLAN.md).

[CANNIER]: https://www.gregorykapfhammer.com/download/research/papers/key/Parry2023-paper.pdf