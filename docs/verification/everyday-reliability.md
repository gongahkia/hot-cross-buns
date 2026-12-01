# Everyday reliability release checks

Use an isolated state directory, synthetic user data, and approved local
providers for live browser runs. Record user-visible outcomes and actual tool
or state changes. Scripted providers verify the harness and its boundaries.
Live providers also verify routing, argument generation, answer quality, and
responsiveness. A journey remains open when required live verification is missing.

| Journey | Acceptance evidence | Baseline or status |
| --- | --- | --- |
| Chat and corrections | A short greeting returns a direct reply. A follow-up uses the current correction and a real tool result when expressly requested. | Live greeting passed. Both overlap answers were right, but the plain route had no tools. An earlier run exposed its routing marker. |
| Memory and retrieval | Save a synthetic fact, reopen chat, retrieve it, revise it, and confirm the old value does not win. | Gateway coverage verifies revision checks and onboarding confirmation. Fresh browser and live recall pending. |
| Scheduling and reminders | Review the exact date, zone, and text. Decline without saving. Approve once, reload, and deliver one literal update. | Earlier isolated browser passed. The fresh gate also checks that a scheduling query does not grant a calendar write. |
| Connectors, MCP, and approvals | Read from a fixture. An unapproved scope stays unavailable. Approve a matching proposal, decline another, and reject obsolete approval identities. | MCP transport and exact-review tests exist. Fresh browser pass pending. |
| File analysis | Preview and read selected content, return grounded results, and preserve originals. A read-only question has no output contract. | Browser extracted PDF page two. The live CSV stalled on its first Work request with a spurious `results.csv` contract. |
| Artifact creation and preview | Generate a requested deliverable, open the retained attachment, and check its bytes or content. Declared outputs must exist. | Browser generated and previewed a DOCX. The filename in the initiating prompt produced a generic host error when absent from the workspace. |
| Specialist delegation | Scope a read-only team and verify independent evidence before combining it. | Gateway team and delegated journey tests passed in the baseline. Fresh browser pass pending. |
| Stop and reconnect | Stop a live run and retain the request. A reconnect reuses running work; an eligible checkpoint resumes without duplicate execution. | Live CSV stopped from the browser. Gateway checkpoint and reconnect checks passed. Fresh browser reconnect pending. |
| Model choice and diagnostics | Choose a configured model, distinguish its provider, and retain a prompt on actionable failures. Measure time to a usable result. | Live OpenVINO greeting passed on the fixed custom path. Broader model comparison pending. |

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
  it. Live argument and latency verification remains open.
