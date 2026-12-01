# Local model release checks

## Design

HCB imports existing local servers through the Chat Completions adapter. LM
Studio, llama.cpp, vLLM and separately managed Ollama share the catalog and
inference API. Tool calls, image handling, structured output and context limits
depend on the installed model and the server's configuration. Evaluate the
server and model together.

Embeddings are an optional retrieval layer. LangGraph supports an embedding
index for long-term memory. OpenAI Agents SDK sessions supply durable
conversation history without requiring a vector service. HCB runs
EmbeddingGemma on its existing Ollama runtime and uses versioned local
indexes, the model's query/document prompts, and its existing lexical fallback.
See [LangGraph memory](https://docs.langchain.com/oss/python/langgraph/add-memory#use-semantic-search),
[Agents SDK sessions](https://openai.github.io/openai-agents-python/sessions/),
[Ollama embeddings](https://docs.ollama.com/capabilities/embeddings), and the
[EmbeddingGemma model card](https://ai.google.dev/gemma/docs/embeddinggemma/model_card).

T3 Code supports explicit assignments to different agent runtimes. OpenAI's
manager pattern has the initiating agent retain responsibility for the final
reply. HCB's team picker uses that pattern with its existing supervisor.
Each selected worker gets scoped tools, a role model, and a step limit. The
run owns the aggregate budget, child lifetimes and evidence. The picker
starts fresh read-only teams in one Work run. It uses the same supervisor as
model-directed delegation, which already supports dependencies, dynamic
roles, CLI specialists, and reviewed coding patches.
See [T3 Code subagents](https://t3code.atomgit.com/en/user/subagents.html),
[T3 orchestration instructions](https://github.com/pingdotgg/t3code/blob/main/packages/provider-core/src/server/orchestrationInstructions.ts),
[OpenAI agent orchestration](https://openai.github.io/openai-agents-python/multi_agent/),
and [HCB subagents](../SUBAGENTS_AND_CLI_INTEROP.md).

## Reproduce

1. Run `make check`. For live evaluation, use synthetic inputs and an isolated
   profile. Build the browser runtime first with `make runtime`.
2. Load the model and run the selected User Work cases with explicit request
   and wall-time limits. Use the profile's imported provider ID as shown in
   [Work evaluation](../WORK_EVALUATION.md). Run development and held-out
   cases separately when comparing profiles. Keep each run's
   `experiment.json`, which records the model, dataset digest, evidence checks,
   failure category and latency.
3. Check local recall against a loopback Ollama runtime with EmbeddingGemma
   installed. The evaluator uses a temporary memory store, measures lexical
   and vector rank on the same cases, and checks a forgotten item against its
   stale index input.

   ```bash
   go run ./scripts/local-recall-eval --endpoint http://127.0.0.1:11434
   ```

4. Check a mixed-model team through the browser gateway. The runner imports
   both catalogs, reviews each assignment, stages a random inventory fixture,
   and scores the worker and manager answers against the source row. The first
   model serves as manager. Use `--scripted-manager` to isolate specialist
   behavior, and report that control separately from fully live results.

   ```bash
   node scripts/local-team-eval.mjs \
     http://127.0.0.1:8080/v1 READER_MODEL \
     http://127.0.0.1:11434/v1 TABLE_MODEL
   ```

## Release evidence

The final serial `make check` passed Go tests and vet, all 255 browser tests,
152 app-host tests, and the OAuth build test. The workrun, orchestrator,
local runtime and retrieval race checks passed. A browser reconnect check
timed out during a run concurrent with live inference, then passed in
isolation and in the final serial suite.

The scripted User Work corpus met 50 of 50 outcome contracts. This covers
the harness and graders with controlled model turns. The live recall
trial used EmbeddingGemma on HCB's app-owned Ollama runtime. It placed 9
of 10 expected notes first, compared with 0 of 10 for lexical matching
on deliberately paraphrased and bilingual queries. The cold index and
first query took 3.19–5.15 seconds across two runs. Warm queries took
66–294 ms. Three unrelated queries returned no hits on the second run.
The forgotten note stayed excluded even when supplied again as an index
candidate. The sample measures recall on ten synthetic queries and
does not establish quality on arbitrary personal data.

The live chat trials use a shared Intel i7-1355U laptop in CPU mode with
bounded request counts and wall time. Compare outputs, source evidence
and elapsed time together when choosing a model for a role. Changes to
quantization, templates, context allocation and concurrent CPU load can
change the results.

| Ollama model | Work case | Wall limit | Model requests | Result |
| --- | --- | ---: | ---: | --- |
| Qwen3 1.7B | Payout reconciliation | 150 s | 1 | Timed out |
| Qwen3 1.7B | Transcript reversal | 195 s | 3 | Timed out |
| Qwen2.5 Coder 1.5B | Transcript reversal | 145 s | 3 | Timed out |
| Granite 4 350M Hybrid | Payout reconciliation | 110 s | 4 | Timed out after two tool failures |
| LFM2.5 1.2B Instruct | PDF-to-memo | 125 s | 2 | Timed out after a tool failure |

These trials used the same OpenAI-compatible Ollama endpoint and a 20K
runtime context. Each model/case pairing ran once with a ceiling of
12 model requests. CPU and memory were shared with regression tests. No
trial completed its artifact checks within the limit. The results establish
a latency and reliability gap for this CPU tier and do not rank the models
on correctness after completion.

The first mixed-provider team ran Qwen2.5 Coder through llama.cpp and
Granite through Ollama. Both assignments reached their selected models.
The reader emitted a JSON example of a tool call as text. The table
specialist failed to read the source, and synthesis reached the wall
limit. HCB now checks for a successful source read before accepting a
selected worker's findings and uses a narrower, read-only synthesis prompt.

The retry used Qwen3 1.7B on both servers. The llama.cpp reader called a
real tool and returned the exact row. The Ollama table worker hit its
transport deadline, and the full run reached the trial's six-minute
limit. A third run used llama.cpp for both roles and the manager. It finished
in 290 seconds with successful source reads. The two workers disagreed,
and the manager chose the wrong row while reporting agreement. The exact
row grader failed. Host-observed reads establish source access and do not
establish that a model interpreted the source correctly.

In a separate live llama.cpp Work trial, Qwen3 extracted an exact
shipment identifier with a verified citation in 19 seconds. On a second
quick extraction, it returned a stock count as a JSON string, which failed
the typed grader. The coding-patch trial with an explicitly configured 8K
profile was stopped at admission. Its initial prompt and tools exceeded the
available input budget, so the case provides no evidence of coding quality.

The local chat router uses a smaller tool-free prompt for conversations
without pending tasks, new files or a plan review. The full routing prompt
still handles those cases. The local routing window is bounded at 90
seconds and can be cancelled. Hosted routing uses a 12-second deadline.
In a live browser-gateway trial, the imported llama.cpp model answered
an ordinary chat question in 9.6 seconds using the server's native JSON
schema support. Earlier trials rejected valid JSON that filled unrelated
routing fields. The simple route now requests just the decision and reply
text and validates the result against the host's allowed actions.

Ollama and llama.cpp received live requests. LM Studio and vLLM have
compatibility-based presets and still need live server/model checks.

## Checkpoint and timing follow-up, 2026-11-30

The same-model pairs used the synthetic User Work fixtures, one Ollama CPU
worker, a 20K configured window, and eight model requests per run. Each arm
ran once with the target model unloaded and once with the target model
resident. The 8K admission check was a separate run and stopped before
inference. The two arms preserve the same model, fixture, and limits. The open
arm skips guided drafts.

| Fixture | Model | Default cold / warm | Open cold / warm |
| --- | --- | --- | --- |
| Payout reconciliation with duplicate and unmatched row instructions | Granite 4 350M Hybrid | Budget / artifact check failed | Artifact check failed / budget |
| PDF-to-memo | LFM2.5 1.2B Instruct | 95 s timeout / 95 s timeout | 95 s timeout / 95 s timeout |

A separate paired check used the same payout data and output graders with
the exact reconciliation syntax. The deterministic arm passed all artifact
checks with zero model requests. The open arm made one model request and
failed the artifact checks. The hard cases had zero passing runs. The sample is too small to rank
models or assess a cloud regression. The higher-reasoning OpenAI QBR baseline returned HTTP 401
before tool execution. The second cloud arm requires a working credential.

The Ollama compatible endpoint used in these trials returned client
latencies without a provider phase breakdown. A separate bounded native
Ollama chat probe measured Granite model loading at about 1083 ms when cold
and 0.9 ms when resident. Its prompt processing took about 402 ms and 34 ms,
respectively. Generation took about 93 ms and 79 ms. Those figures describe
the short native probe only. Their difference does not identify the cause
of the longer Work timeouts. HCB leaves absent provider phase values empty.
[Ollama native usage metrics](https://github.com/ollama/ollama/blob/main/docs/api/usage.mdx) ·
[llama.cpp compatible timing fields](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md)

### Recovery and tool follow-up, 2026-11-30

The original payout prompt now qualifies for exact reconciliation when its
additional clauses match the supported duplicate, unmatched-row, and decimal
rules. Cold and warm default runs passed the unchanged graders with zero
model requests in 0.24–0.51 seconds. The open loop still timed out at 85
seconds. Its latest trace shows Granite selecting the correct source files
but omitting the required amount column. The tool now describes the nested
input schema and can fill output filenames when the task contract uniquely
identifies them.

The cold LFM2.5 document follow-up extracted the PDF successfully through
`read_file` with line bounds, then wrote plain text to the DOCX path and
timed out at 110 seconds. The 180-second warm run also failed. Across two
completed requests from that warm run, Ollama's own log recorded about
62–73 seconds of prompt processing and 1–11 seconds of generation. These
are individual measurements on the shared CPU host. The scripted browser
control verified that a failed read reaches the model as bounded diagnostic
feedback and that the recovered PDF read preserves its page numbers.

Browser recovery checks exercise transport reconnect, native process loss
in foreground and background chats, one execution of a completed write,
changed staged bytes, and an uncertain external receipt. A stopped request
and a second worker crash have separate regression tests.

## Local Only and grounded DOCX follow-up, 2026-11-30

The Local Only browser control imports a keyless `/v3` loopback catalog,
assigns its model to a specialist and uses it in chat. Separate native tests
check that hosted inference is refused before dispatch. The grounded DOCX
control resumes after native worker loss, reopens the completed document, and
records exactly one write. A transient archive-index notice previously changed
the replay prompt fingerprint even when the reference content stayed the same.
Work replay now omits those notices while keeping the reference content and
policy checks.

On the same Intel laptop, the grounded QBR path sent 683–689 prompt tokens
in the measured LFM2.5 1.2B requests. An earlier tool-driven attempt sent
about 2,700 in its first request. The runs used the same synthetic source
file and took place during integration. LFM2.5 also failed the narrower
seat-count and renewal-date brief. It paraphrased text in the quotation
field, then declined the fallback excerpt. Qwen3 1.7B and 4B each timed out
on the larger brief at 110 and 165
seconds respectively, before returning a first response. None of these live
drafts passed the file and evidence graders. The workflow passed with a
scripted model, including a restart between requests.

For a local release, run the same held-out Work cases with cold and resident
models against each candidate runtime. Keep the dataset, graders, model
family, context and deadlines explicit. Qualify each model for a role only
after it passes the artifact and evidence checks within the published time
budget. Include at least one source-document draft, a structured extraction,
an ordinary tool-driven Work run and a read-only specialist handoff. Report
scripted gateway and browser controls separately from live inference.

## Model selection and runtime routing

Cursor documents a classifier that selects a model per request using task type
and complexity, an optimization mode, and the team's allowed model pool.
Claude Code's `opusplan` assigns planning and execution to different models.
RouteLLM benchmarks the trade-off between routing to a lighter model and using
a stronger one. LiteLLM also supports deployment-level latency routing and
affinity, which address availability and cache reuse. These patterns solve
different parts of local response time.
[Cursor Router](https://cursor.com/docs/cursor-router) ·
[Claude Code model configuration](https://code.claude.com/docs/en/model-config#opusplan-model-setting) ·
[RouteLLM](https://github.com/lm-sys/RouteLLM) ·
[LiteLLM routing](https://docs.litellm.ai/docs/routing)

HCB already decides whether a turn needs Work and lets users assign specialist
models. Start evaluating model selection by replaying task classes against the
existing graders. Use host-known task shape, context and tool requirements to
select eligible deployments. Within that set, prefer a model with passing
results and low latency for the task, including queue and model loading time.
Keep an active run bound to its model across checkpoints. A manual model choice
takes precedence, and the inference policy bounds the candidate set. Evaluate a
classifier only if it improves on these rules enough to cover its own latency.

Compare a candidate routing table against the best single installed profile on
separate tasks. Score pass rate, wrong routes, time to first useful answer and
end-to-end completion. Report cold and resident measurements separately and
count the time spent on failed attempts. A fallback may use a remaining budget
before a tool executes or at a verified replay boundary. A timeout alone cannot
establish whether a mutation took effect.

### Laptop provider trial, 2026-11-30

The Intel i7-1355U laptop has Iris Xe graphics and 16 GB of RAM. LocalAI and
Ollama used the same Qwen3 1.7B GGUF bytes. OpenVINO and MLX used INT4
conversions of that model. HCB used synthetic sources, a Local Only profile,
and the same exact identifier grader. The first scored request followed API
readiness and can include model loading. The repeat reused the endpoint.
Formats, context windows, reasoning settings and native schema support varied.
Some runs overlapped setup or another trial on this shared host. Each cell is
one trial, so the results describe these profiles and provide no general
runtime ranking.

| Runtime | Identifier, first / repeat | QBR memo | Held-out policy comparison |
| --- | --- | --- | --- |
| OpenVINO 2026.4.1, Iris Xe | Pass 4.10 s / pass 3.78 s | Source validation failed, 48.37 s | Input budget exhausted after initial tool work, 80.61 s |
| LocalAI 5.1.0, Vulkan backend | Pass 26.58 s / 55 s deadline | Provider HTTP 500 | 95 s deadline |
| MLX LM 0.32.2, CPU | 75 s deadline / 55 s deadline | 100 s deadline | 8K profile rejected at admission |
| Ollama 0.40.7, CPU | 75 s deadline / 55 s deadline | Provider HTTP 400 with native schema enabled | 95 s deadline |

OpenVINO also passed a real arithmetic chat turn through the HCB browser
gateway in 19.78 seconds, after review, catalog import and explicit model
selection. Both successful OpenVINO extraction trials used one model request.
The LocalAI extraction repeat received its first response in 3.06 seconds and
then ran out of time on a second attempt. The grader must count the whole run
and its result when comparing this with the single-call passes. The OpenVINO
transcript trial reached inference at 16K and stopped on a second turn with no
visible text or tool calls. The held-out policy case then reached a later prompt
that exceeded the available context. These failures show why runtime readiness,
output validation and context eligibility need separate entries in a routing
evaluation.

After restarting OpenVINO and stopping the other inference processes, a further
8K extraction trial fell back to the full Work loop after one model response.
The fallback request needed an estimated 9,489 input tokens, above the
6,128 available, so HCB stopped before a second model request. At 16K the next
trial reached inference and timed out at 75 seconds. Its repeat passed in
3.46 seconds. Across all five scored OpenVINO extraction trials, three passed.

LocalAI also loaded the Qwen3 4B catalog with Vulkan. Both 4B Work trials used
16K and native schema disabled. The QBR memo and held-out policy comparison
timed out at their 100 and 95 second limits, respectively. SGLang was skipped
on this host. Its published Intel targets include Arc B-Series and Xeon. This
host has Iris Xe and no AMX instructions.
[SGLang supported hardware](https://github.com/sgl-project/sglang#supported-hardware)

### Role checks after the bounded draft change, 2026-11-30

The grounded DOCX request now asks for headings, source IDs and any operands
needed for a percentage. HCB copies the selected excerpts, calculates the
percentage, and verifies the saved DOCX. If a response fails validation, HCB
uses the first attempt's elapsed time to decide whether to attempt a repair.
The exact-string extraction path can also derive a citation when the complete
value appears at the location supplied by the model. These paths use the
existing artifact and transaction checks. Ordinary Work on larger context
profiles still uses the general tool loop unless the user requests a grounded
draft explicitly.

The QBR grader accepts either `3 remain open` or `three remain open`, since
the input PDF uses the digit. It still checks the count, status, dates,
citations and calculated 80% adoption. With a 55-second deadline, OpenVINO
Qwen3 1.7B produced the required memo in 8.55 and 9.79 seconds. Each pass
used one model request and 91 reported output tokens. The earlier traced run
spent 51.1 seconds on an invalid first response and had 3.7 seconds available
when it started the repair.

These Local Only trials used synthetic material on the same shared laptop.
The scored Work profiles used 16K context windows and per-trial deadlines.
A pass on a narrow case does not establish reliability on general Work.
The memo is extractive and retains spacing artifacts from the PDF extractor.

| Installed profile | Live role result |
| --- | --- |
| OpenVINO Qwen3 1.7B, Iris Xe | QBR memo passed twice. Exact sourced identifier passed in 4.59 s. |
| LocalAI Qwen3 1.7B, Vulkan | Exact sourced identifier passed in 11.74 s. |
| LocalAI Qwen3 4B, Vulkan | QBR memo reached its 65 s deadline on the first response. |
| Managed Ollama Qwen3 1.7B, CPU | Exact sourced identifier passed in 37.19 s. |
| Managed Ollama Qwen3 4B, CPU | Exact sourced identifier passed in 50.18 s with reasoning disabled for native structured requests. The QBR memo still reached its 60 s deadline. A prior memo request hit the output limit without visible text. |
| Ollama Qwen2.5 Coder 1.5B, CPU | Basic Python Q&A passed through the browser gateway in 45.31 s. The verified file-edit fixture timed out at both 60 s and its original 120 s limit. The source stayed unchanged and the candidate grader failed. |
| Ollama Granite 4 350M Hybrid, CPU | Exact sourced identifier passed in 26.06 s on the follow-up, using four requests. An earlier run reached its 45 s deadline, and a separate chat smoke test returned the wrong answer. |
| Ollama LFM2.5 1.2B Instruct, CPU | The short PDF-to-DOCX brief passed in 9.92 s with native JSON schema enabled. The two prompt-only attempts failed validation, and the larger memo trial with prompt-only output also failed. |
| Ollama EmbeddingGemma, CPU | Semantic recall returned the expected entry first in 9 of 10 paraphrase queries, versus zero with lexical recall alone. The forgotten entry was excluded and none of the three unrelated queries returned a vector hit. |
| MLX LM Qwen3 1.7B, Linux CPU | The end-to-end arithmetic chat check reached its 75 s deadline after the provider received the request. |

For the LFM2.5 profile, **Connect a local server** uses the **Use server JSON
schema support** setting. Keep it enabled when importing the tested Ollama
endpoint for grounded briefs. The live OpenVINO specialist-team follow-up
assigned the Iris Xe profile to both a source reader and a table analyst.
Both workers were still running when the 100-second limit expired. The
passed single-document and extraction cases provide evidence for those roles.
Larger Work and specialist teams need separate qualification before automatic
routing.

The full Go suite and vet passed. Race checks passed for Work, its evaluator
and the Chat Completions adapter. The Work journey and model settings suites
passed all 22 gateway tests, including grounded DOCX checkpoint recovery.

### Cross-family Work and selected inputs, 2026-11-30

Compact Work uses the approved input types and artifact contract to prioritize
existing readers and writers. Startup leaves room for tool results, and the
other permitted tools remain discoverable. Large selected text inputs can be
read by exact attachment reference and paged. Table reads can return a row
range. The same reconciliation tool accepts selected and frozen workspace
tables, with exact input references in its outputs.

A fresh local file submission enters scoped Work directly when there are no
existing task targets or plan review. For requests that still go through the
conversation model, prompt selection and continuity fitting reserve space for
the host clock and structured repair message.

The new gateway fixture uses ordinary chat to compare two uploads and opens
the staged workbook. It checks duplicate and unmatched rows, exact totals,
and both output files. An 8K Work test also covers the initial attachment
reference and first evidence page. A 131K control receives the original
attachment payload.

The live sweep used OpenVINO Qwen3 1.7B on Iris Xe with a 16K context window,
one trial per case, deadlines of 28–50 seconds, and Local Only enabled. It
covered evidence inspection, documents, rule-backed reconciliation, a formula
workbook, a presentation, a code patch and interview synthesis. The grounded
memo passed in 12.26 seconds with one model call. The exact reconciliation
passed in 0.37 seconds with zero model calls. The five general Work cases
reached their deadlines while waiting for the provider. Interview synthesis
received one response before timing out on its second request. The remaining
four reached their deadlines on the first response. The trace cannot resolve
provider queueing, prompt processing and generation without server metrics.

The ordinary-chat upload probe also reached the running Work state on the
same live profile after the direct admission change. It produced no verified
workbook within the 90-second probe limit. The gateway fixture's passing
result covers input selection, tool execution and artifact verification with
a scripted model. The live upload workflow still needs model qualification.
