# Why use PUL over broad integration platforms?

Broad integration platforms are useful when the main problem is catalogue breadth.

PUL is useful when the main problem is safe execution across an AI-app ecosystem.

## PUL's wedge

PUL is designed around these non-negotiables:

- CLI-first install and operation
- local mode and server mode
- cloud-agnostic runtime
- app-token authentication
- app-level operation allow/deny policy
- approval gates for risky execution
- receipt for every success, failure, denial, approval, and rejection
- PUL operation naming: `<domain>.<provider>.<verb>`
- Go single-binary distribution path

## How PUL learns from broad catalogues

PUL can import broad catalogue metadata into PUL integration packs, but execution still happens through PUL controls.

```text
external app/function catalogue
          ↓
PUL catalogue normaliser
          ↓
PUL integration pack
          ↓
PUL operation registry
          ↓
policy → approval → execution → receipt
```

## Why this matters

Your apps should not choose between "build every connector from scratch" and "outsource your execution layer to another platform".

PUL gives a third option:

> Import broad catalogue patterns, then run them inside your own governed execution layer.
