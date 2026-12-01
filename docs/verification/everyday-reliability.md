# Everyday reliability release checks

Use an isolated state directory, synthetic user data, and approved local
providers for live browser runs. Record user-visible outcomes and actual tool
or state changes. Scripted providers verify the harness and its boundaries.
Live providers also verify routing, argument generation, answer quality, and
responsiveness. A journey remains open when required live verification is missing.

| Journey | Acceptance evidence | Baseline or status |
| --- | --- | --- |
| Chat and corrections | A short greeting returns a direct reply. A follow-up uses the current correction and a real tool result when expressly requested. | The live greeting, overlap, and corrected overlap passed in the browser. The correction used the new interval in a successful calculator call. |
| Memory and retrieval | Save a synthetic fact, reopen chat, retrieve it, revise it, and confirm the old value does not win. | Live browser recall returned the old value before the edit and the new value after edit and reload. The gateway covers revision checks and forgetting. |
| Scheduling and reminders | Review the exact date, zone, and text. Decline without saving. Approve once, reload, and deliver one literal update. | Fresh review and single delivery passed with no preapproval definition. Calculation requests used read-only tools. |
| Connectors, MCP, and approvals | Read from a fixture. An unapproved scope stays unavailable. Approve a matching proposal, decline another, and reject obsolete approval identities. | A local Streamable HTTP MCP fixture received exactly the authorized read. The browser showed the result and a later decline left the dispatch count unchanged. |
| File analysis | Preview and read selected content, return grounded results, and preserve originals. A read-only question has no output contract. | PDF page extraction passed. Both live table totals matched native row evidence with no output contract or mutation. |
| Artifact creation and preview | Generate a requested deliverable, open the retained attachment, and check its bytes or content. Declared outputs must exist. | Fresh browser previews showed the expected DOCX content and XLSX formula. The missing workspace reference gave a clear explanation and the retained attachment opened. |
| Specialist delegation | Scope a read-only team and verify independent evidence before combining it. | The browser returned 46 from two separately verified counts. Gateway tests exercise team scopes and independent steps. |
| Stop and reconnect | Stop a live run and retain the request. A reconnect reuses running work; an eligible checkpoint resumes without duplicate execution. | Live CSV stopped from the browser. A browser reload kept the running calculation. Gateway checkpoint checks exercise backend termination and durable restart. |
| Model choice and diagnostics | Choose a configured model, distinguish its provider, and retain a prompt on actionable failures. Measure time to a usable result. | The browser selection reached the chosen fixture model. OpenVINO returned live results. CPU Ollama Qwen3 4B twice reached the five-minute provider timeout. |

## Round 1 observations

- On December 1, 2026, the live OpenVINO Qwen3 1.7B baseline answered overlap
  and corrected overlap after 47.2 s and 39.0 s at the provider. Both requests
  were tool-free. The CSV request did not receive headers before cancellation
  at 107.4 s. Its 18,669-byte request declared Draft mode, a required `results.csv`,
  and coding tools. A previous browser trial stopped at 103 s.
- The custom `/chat` proxy path stopped at 5 s before the same provider could
  return inference. Commit `22f8f17df` uses the inference timeout for configured
  chat paths. A fresh T3 browser greeting returned through `/chat` in 20.6 s.
  Runtime status probes retain their 5 s response-header limit.
- Commit `5daf72ccb` keeps source format mentions in Inspect unless the current
  request gives a creation cue or selects a deliverable. Before the change,
  regression cases for a CSV, workbook, and PDF incorrectly required output.
  Targeted Go classification tests passed after the change.
- Commit `3b89e8cce` explains the missing-workspace-file case without weakening
  file access boundaries. Both preview scope tests passed. In the browser,
  the generated DOCX attachment opened with its expected extracted content.
- The baseline web suite passed 277 checks. The two new explicit calculator
  tests failed against the baseline binary because it called the conversational
  router. The updated runtime passed both checks using the real calculator at
  16,384 and 131,072 context limits. The first live rerun reached `calculate`,
  but supplied bare clock times without dates or offsets, so the tool rejected
  it. Round 2 retested the live arguments and latency.

## Round 2 observations

- A direct warm replay of the original CSV request took 90.9 s to return its
  first tool call. An otherwise identical OpenVINO replay with
  `reasoning_effort` set to `none` took 2.8 s and chose a different tool. These
  are first-response measurements. They do not establish the correctness of
  an end-to-end CSV run. The OpenVINO Chat Completions API documents the option.
  [Provider reference](https://github.com/openvinotoolkit/model_server/blob/main/docs/model_server_rest_api_chat.md)
- Custom providers can opt in with `provider add --reasoning-effort LEVEL` or
  `reasoning_effort` on the provider configuration. HCB sends no effort override
  when the setting is absent. Use the option only with a compatible endpoint.
- A smaller overlap input schema preserved the distinction between the proposed
  time and reference interval. HCB accepts timestamps with a complete date and
  explicit offset at minute or second precision. The compact prompt keeps prior
  chat messages for corrections and excludes retrieval timestamps. The live
  original and corrected checks completed in 37 s and 31 s, with successful
  overlap and non-overlap results. Scripted gateway checks cover 16K and 131K
  context profiles, and unit checks cover interval boundaries and offsets.
- A live run repeated the same invalid arguments across model turns. Tagged
  deterministic validation failures now stop after two identical rejections.
  Changed arguments and transient tool failures can still recover. A browser
  run confirmed the reason appeared in the failure message.
- An additional named-source case exposed `Add up ... in expenses.csv` as a
  false deliverable. It now stays read-only unless the request makes a separate
  artifact request such as `write totals.json`.

## Round 3 observations

- Compact source inspection prioritizes tools for the selected formats and
  keeps earlier chat messages without the surrounding task metadata. An early
  model-driven sum read only a partial table and included rejected rows. It
  nevertheless claimed success with $58.75. The native `sum_table` operation
  applies the requested header/value filters to every row and reports exact
  decimal totals with the original worksheet or CSV row numbers.
- The original expenses prompt returned $56.25 from rows 2, 4, and 6 in 51 s.
  A fresh attachment with different columns, filter values, and credits
  returned $27.80 from rows 2, 5, and 6 in 58 s. Both were live OpenVINO
  Qwen3 1.7B browser runs using the explicitly configured effort override.
  The original run repeated a successful read-only sum. No file was changed.
  The XLSX and CSV unit cases use different operands and exclusions.
- The full gateway rerun caught a compact Draft regression in which automatic
  calculator exposure left insufficient startup budget for `reconcile_tables`.
  Automatic table math exposure now applies to Inspect. The reconciliation
  regression passed with the required writer and reconciliation tool visible.
- Live coverage on this host is limited to usable local inference. The larger
  CPU model twice reached the header timeout without a complete response. Tests
  exercise the branching and permissions on a 131K scripted profile. Service
  accounts, vendors, and external writes use controlled fixtures in this pass.

## Final browser regression cases

- Qwen3 1.7B initially repeated an old saved value even though the current
  value reached the provider. The compact routing prompt now puts current
  memory after earlier replies. After editing the synthetic fact and reloading
  the browser, the live response used its new value. The gateway regression
  uses a different fact and keeps the earlier reply in context.
- A fresh overlap case checked an instant exactly at the end of a reservation.
  The first version copied clock times into UTC and got the correct yes/no
  answer for the wrong operands. The revised schema explains signed offsets
  explicitly. The fresh browser run sent `-04:00` on every operand and returned
  no overlap. Unit coverage includes offset-equivalent instants and both ends
  of half-open intervals.
- In the same fresh browser profile, the next request analyzed the original
  CSV in 58 s. The native receipt recorded $56.25 from rows 2, 4, and 6, and
  the response displayed each matching date and amount. The same local model
  handled both requests in one conversation.
- A separate profile running an archive of the committed code answered a fresh
  greeting with one provider request in 6.1 s. A declined reminder created no
  scheduled definition. A different reminder approved once produced one
  completed job and one inbox entry. Its single notification remained visible
  after a browser reload. Both reminder requests used zero model calls.
- The clean build reproduced a separate 16K Draft loop. Compaction displaced
  recent table receipts and the run exhausted its 24 steps rereading the same
  files. Compact startup now reserves a quarter of the input budget for tool
  exchanges and evidence, with a 2,048-unit minimum. The original regression
  reached both deliverables in four model turns with one read of each table.
  An independent variant with different column names, signed debit amounts,
  and different wording also passed.
- A live chat reply opened with a routing marker followed by ordinary prose.
  It started unnecessary Work and took three model requests. Plain chat now
  requires a standalone marker for routing and allows one tool-free repair
  when the reply mixes forms. The original phrasing returned ordinary text
  in one 7.1 s provider request. Fixtures verify mixed and repeated invalid
  responses and valid Work and reviewed Plan routes.
- A separate follow-up repeated the previous answer. Its provider request held
  the same turn in recent messages and recalled history. A controlled replay
  reproduced the stale answer with both copies and answered the current question
  with one copy. Recall now skips a turn already included in full. The regression
  keeps older same-chat turns and separate-chat turns available.
- Repeated terminal checks reproduced a receipt race. A matching duplicate
  could return the interim claim while the original dispatch was still
  recording its outcome. It now waits on the existing dispatch lock and rereads
  the same receipt. A claim left by a crash stays uncertain. The external
  execution package passed 80 repetitions, and it and the action log passed
  five repetitions under the Go race detector.
- The final clean-build T3 Code run used Qwen3 1.7B via OpenVINO. The original
  plain chat and the morning follow-up each used one tool-free request, in
  5.1 s and 3.3 s at the provider. The morning request carried no duplicate
  archive entry. In the same conversation, the native calculator verified
  that the start of a leap-day reservation was included at `UTC+05:30`.
  The native table tool then totaled $30.00 in 33 s from rows 3, 4, and 6 of
  a fresh CSV, including a refund. The source hash matched the original file.

## Release gate

The clean snapshot at `208b8ed16` passed `make check` with Go tests and vet,
279 web tests, 154 desktop-host tests, and the OAuth build test. The web suite
verified recovery under the original Work identity, a single retained write
after resume, and an uncertain approval receipt after dispatch and process loss.
The live browser and automated checks used isolated state and synthetic data.
