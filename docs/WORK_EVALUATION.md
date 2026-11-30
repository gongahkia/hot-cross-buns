# Full Work evaluation

**Interface status:** Hot Cross Buns runs as a local browser app (`make run`). Shell examples below are source-checkout developer operations with an explicit internal opt-in; see [development instructions](DEVELOPMENT.md). They do not install or enable a public CLI.

`hot-cross-buns work eval` evaluates target `work.v1` through the actual Work service,
manager, supervisor, Code adapter, tools, contracts, history, and delivery
store. It is Hot Cross Buns's only product evaluation runtime.

## Local experiments

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval validate internal/eval/testdata/work-v1/dataset.json
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval run internal/eval/testdata/work-v1/dataset.json \
  --id enabled --attempts 2 --report-dir /tmp/hot-cross-buns-enabled
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval run internal/eval/testdata/work-v1/dataset.json \
  --id holdout --split held-out --attempts 2 --report-dir /tmp/hot-cross-buns-holdout
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval run internal/eval/testdata/work-v1/dataset.json \
  --id disabled --attempts 2 --delegation=false --report-dir /tmp/hot-cross-buns-disabled
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval compare /tmp/hot-cross-buns-disabled/experiment.json /tmp/hot-cross-buns-enabled/experiment.json
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval show /tmp/hot-cross-buns-enabled/experiment.json
```


For a matched live comparison, build the runtime and select the same case,
provider, model, and limits for both arms. The pair runner retains each raw
experiment and invokes the existing comparison. Use `--first open` to reverse
the order on another run. Record model residency separately for cold/warm
local comparisons.

```sh
make runtime
node scripts/work-eval-pair.mjs internal/eval/testdata/user-work-v4/dataset.json \
  --provider PROVIDER --model MODEL --case payout-reconciliation \
  --max-model-requests 12 --timeout-seconds 150 --report-dir /tmp/hcb-paired
```

Use a new report directory for each experiment. For example,
`--disable-role source_researcher` permits an individual role ablation. Unknown
or repeated roles are rejected before creating an experiment. Reports expose delegation/routing differences;
comparison requires the same dataset identity, number of trials, and scripted
versus live mode. The dataset identity includes source file contents and modes.
An optional declared `fixture_sha256` pins bytes and makes mismatch a validation
error. Fixture symlinks, paths outside the dataset, unknown graders, and invalid
contracts are rejected.

### Diagnose a failed run

Read the **Failure diagnostics** section in `report.txt`, or run `work eval
show` on the saved `experiment.json`. It shows the last model attempt, its
observed HTTP stage, time left at dispatch, tool and approval time, and any
structured validation rejection or guided extraction fallback. A context
rejection shows how many input tokens were estimated and how many were
available. The same summary appears in Work recovery when a timed-out task
is opened for inspection.

For per-attempt details, inspect `trace.json` at the trial's `trace_path` or the
`spans` embedded in its report. Chat Completions traces record connection,
request write, first response byte, response headers and body milestones when
observed. Times are offsets from HTTP dispatch. `context_deadline` means the
request context expired, and `http_timeout` means the client or transport timed
out while the outer context still had time. Waiting for a response can include
server queueing, model loading, prompt processing and generation. Those
provider phases are only shown when the provider supplies them. Failure
reasons use host-defined codes without adding prompts or raw response bodies.

The checked-in corpus contains 24 tasks, six in each family: evidence research,
tables/documents, code integration, and continuation/control. Each family has
four development and two held-out cases. The corpus covers conflicting sources,
missing evidence, extraction failure, secret exclusion, role authority, duplicate
and missing table values, exact decimals, independent/overlapping patches,
combined verifier failure, sequential conversation state, old-parent branches,
contract fidelity, budget exhaustion, and invalid tasks. Dedicated integration
tests additionally exercise connected/web evidence follow-ups, native Code
follow-ups with frozen project configuration, live approvals/control, scheduling
crash boundaries, and apply-time conflicts.

The separate [User Work benchmark](USER_WORK_BENCHMARK.md) contains eight
non-coding tasks with small realistic source folders. It probes whether Hot Cross Buns
can finish source comparison, action extraction, exact arithmetic, table
reconciliation, uncertainty handling, untrusted-source handling, continuation,
and CSV cleanup. Its scripted turns calibrate the harness and graders; live
model runs are needed to assess usefulness. All eight current cases are
development cases because each has been inspected during iteration.

The [expanded User Work benchmark](USER_WORK_V2_BENCHMARK.md) contains 21
non-coding tasks with briefs, email drafts, presentations, and a saved-web
source interpretation case. It retains the first eight probes and reserves four
new tasks as a held-out split.

The [30-task User Work benchmark](USER_WORK_V3_BENCHMARK.md) preserves those
21 cases and adds nine distinct jobs: inbox triage, scheduling across UTC and
SGT, policy comparison, survey analysis, budget scenarios, file cataloging,
transcript decision reversal, customer FAQ drafting, and a coordinated
internal/customer update. The nine new cases are six development and three
held-out tasks. Scripted checks calibrate the corpus; live model performance
has not yet been measured for version 3.

The [50-task User Work benchmark](USER_WORK_V4_BENCHMARK.md) keeps the prior
30 cases and adds document generation, visual/design assets, formula-driven
workbooks and charts, PDF intake, deck editing, batch file organization, and
longer research synthesis. New deterministic graders inspect document text,
workbook formulas, and chart presence. Its scripted pass rate is a harness check,
not a live usefulness score.

`development` is the default split. `held-out` and `all` require an explicit
`--split` selection; a development report retains only selected development
case metadata, rather than copying held-out scripts into its report directory.
This prevents routine iteration from accidentally consuming held-out material.

Scripted runs exercise product execution and grader mechanics. Disabling a tool
needed by a fixed script is an execution ablation; the resulting pass-rate change
is not evidence that delegation improves a live model's reasoning. No provider
quality threshold is selected from scripted measurements.

## Grading and retained reports

`dataset.json`, `experiment.json`, per-trial JSON, readable `report.txt`, private
Work state, and bounded metadata traces are retained locally. Trial records
include contract/policy/source hashes, fixture identity, split, harness, usage,
latency, independent grades, and conversation/revision/bundle identifiers.
Grader definitions and answers remain outside agent-readable source roots.

Deterministic graders check actual artifact text, workbook cell values, status,
contract digests, source integrity, quotation/source references, tool denials,
candidate status, and replay constraints. Every Work trial also inspects its
canonical history, snapshot/revision/manifest provenance, verification state,
delivery state, recovery eligibility, and external-action safety. A passing file-format validator does
not imply correct cell values or supported prose. Grader soundness tests include
fabricated quotations, nonexistent citations, wrong text, missing output, and
fixture mutations. Source integrity is independently checked after every trial.

Reports distinguish grading outcomes from execution outcomes. An expected budget
refusal may pass its test while still appearing as budget exhaustion in execution
counts. Categories include task, fixture, provider, sandbox/setup, grader,
timeout, cancellation, and budget. Reports display denominators, per-case trial
counts, at-least-one success, and success on every trial. Model requests,
unreported usage, retries, malformed-call tool-surface fallbacks, interventions,
tool failures, artifact checks,
unsupported exact quotations, latency, and token totals are reported. Semantic
entailment and cost are not inferred from those counters.

## Budgeted live execution

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval run internal/eval/testdata/work-v1/dataset.json \
  --id live-baseline --live --provider PROVIDER --model MODEL \
  --max-model-requests 256 --timeout-seconds 1800 --attempts 2 \
  --report-dir /tmp/hot-cross-buns-live-baseline
```

Provider, model, request budget, and wall budget are mandatory with `--live`.
The request budget is shared across cases, children, retries, and follow-ups.
Token enforcement depends on reported usage; concurrent calls can overshoot the
reported-token boundary. Synthetic model turns never count as live validation.

For a matched comparison, use the same live case with and without
`--agent-loop`. That flag skips guided execution and keeps the same Work
completion checks. To opt into guided extraction, use
`Quick extraction: Turn transcript.md into decisions.json with fields owner and due_date.`
The receipt records exact source quotations and locations. Use separate graders
to check that values follow from those quotations. An unambiguous request such as
`Reconcile left.csv against right.csv by id and amount. Produce checked.xlsx and memo.md.`
uses the deterministic reconciliation tool without model inference.

`.github/workflows/work-live-eval.yml` provides manual dispatch behind a named
environment and explicit opt-in variable. Repository administrators must configure
the environment's required reviewers and credentials; that external protection
is not established by committing YAML.

## Independent synthesis rubric

The versioned `synthesis-rubric.json` defines two criteria with five anchored
scores each. A separate tool-free judge receives retained textual deliverables
and evidence, not the producing agent's private transcript. Nonzero scores must
cite text actually present in the judging input.

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval judge-rubric /tmp/hot-cross-buns-live-baseline/experiment.json \
  --live --rubric internal/eval/testdata/work-v1/synthesis-rubric.json \
  --provider JUDGE_PROVIDER --model JUDGE_MODEL \
  --max-model-requests 32 --timeout-seconds 300 --output /tmp/judgements.json
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval calibrate-rubric /tmp/judgements.json /tmp/human-scores.json
```

`judge-rubric --live` explicitly sends retained textual artifact/evidence content
to the judge provider. Rubric results are labeled uncalibrated. Human annotations
use rubric-report v1, `source: "human"`, a named `reviewer`, matching experiment,
rubric and input hashes, and selected trial/criterion scores. Calibration reports
pair counts, exact agreement, agreement within one point, and mean absolute
error. Synthetic calibration tests verify arithmetic only. No real human
calibration or live synthesis-quality result is claimed by the local corpus.

## Optional export

`HOT_CROSS_BUNS_OTLP_ENDPOINT` enables bounded metadata-only OTLP HTTP/JSON export at the
end of Work. Parent/child, model attempts, tools, and sealing are represented in
local trace v1. Prompts, arguments, source contents, and private replay are
excluded. The trace retains exporter errors; exporter failure does not replace
local execution state. Traces are bounded to 512 spans; the dropped count is
explicit. The OTLP endpoint can target a compatible collector, including a
Langfuse pipeline, without another custom runtime.

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns work eval export-langsmith /tmp/hot-cross-buns-enabled/experiment.json
```

This command requires `LANGSMITH_API_KEY`; `LANGSMITH_ENDPOINT` can override the
API base. It creates dataset/example/experiment associations, exports the trace
hierarchy and independent scores, and attaches feedback to the corresponding run.
It uploads metadata rather than task contents or hidden grader answers. Local
HTTP tests cover associations, hierarchy, redaction, and failures. Hosted round
trips require a separately authorized execution with valid credentials.
