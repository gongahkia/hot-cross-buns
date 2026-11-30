# T3 browser field trials

The trials used isolated HCB profiles and synthetic local workspaces. Prompts
were entered through the T3 browser composer and selected outputs were opened
through the file pane. The fixture cases replay a known sequence of model
choices against the native Go runtime. They test whether HCB can carry out and
deliver the work. They leave live model reasoning and task success unmeasured.

## Results

| User task | Observed result |
| --- | --- |
| Turn a quarterly PDF and account note into an executive DOCX | The first run produced the memo but failed completion because the input PDF had become a required output. After the fix, the same prompt completed and the memo preview included 80% adoption, 15 closed tickets, three open tickets, the renewal date and the unapproved expansion. |
| Build a staffing scenario workbook and recommendation | Both outputs completed. The XLSX contained the expected input-linked attendance, capacity and cost formulas. The recommendation chose five staff at $1,900 for 135 expected attendees. The initial viewer exposed only the first sheet. The updated viewer let the browser open Scenarios and read the formulas. |
| Prepare separate internal and customer incident drafts | Both files completed. The internal brief kept the unverified cause and ticket number. The customer draft omitted both, preserved the partial recovery and promised the next update by 14:00 UTC. The run retained no external-action receipt. |
| Organize three notes with colliding names | The mapping listed the original names and two distinct suffixes. All three staged copies were byte-identical to their inputs. |
| Update an existing monthly review deck | The generated deck contained the October label, updated availability, the preserved next-action section and the fourth slide with the provisional latency caveat. All four appeared in the preview. |
| Find the final reconciliation in a long rollout log | The 32,768-token profile failed budget preflight before a Work model turn. The 131,072-token profile retrieved the second retained evidence page and reported 112 unique tickets from 118 imported minus six duplicates. |
| Combine two independent specialist reads | The browser returned both source counts and their total of 46. |
| Stage and review a small code change | The coding fixture staged a patch after `git diff --check`. The retained patch opened in the diff pane. |
| Open a patch received from a colleague | The browser initially rejected the UTF-8 `.patch` attachment. After admitting patches through the shared text boundary, the same upload opened in the diff pane with the expected removed and added rows. |

The live attempt used a single synthetic read-only stock reconciliation with
the configured OpenAI model. The provider returned HTTP 429 with
`insufficient_quota` before tool execution. The rerun after the diagnostic
fix displayed the quota explanation and retained the user's message.

## Follow-up trials

| User task | Observed result |
| --- | --- |
| Find the final reconciliation with 32,768- and 65,536-token models | The original 32K startup estimated 63,457 tokens against 26,624 available. The smaller Work prompt, deferred tool schemas and reserved host clock space let the same task read through the retained log. The 32K run completed in 10 Work turns and 12 model requests, including two compaction calls. The 64K run completed in five turns. Both displayed the correct result of 112 unique tickets. |
| Build the staffing workbook and recommendation with a 32,768-token model | The run discovered the workbook writer and completed in six Work turns. The sealed contract required both files. The Scenarios preview displayed input-linked formulas for attendance, staffing capacity and cost. |
| Omit the staffing recommendation deliberately | Before the fix the workbook alone passed. After the fix the same prompt retained both requirements, the browser reported `recommendation.md` was missing when retries ran out, and the manifest recorded a failed run. |
| Use the PDF and account note to generate a DOCX | Only `memo.docx` was required. Its preview showed 96 of 120 active seats, 15 closed and three open tickets, the renewal date and the unapproved expansion. |
| Compare four customer interviews | The run required and produced `findings.md` and `themes.json`. The files distinguished a daily digest from urgent alerts, attributed a quote to its participant and kept the sample-size caveat. |
| Prepare internal and customer incident updates | The run required both drafts and produced them. The customer draft reported partial recovery and a 14:00 UTC update while leaving the internal ticket and unverified cause in the internal brief. |
| Review an attachment from a colleague | Both `.patch` and `.diff` uploaded from the browser composer and opened in the diff pane. The preview showed the one deleted and one added line in `jobs.js`. |
| Delegate a source check to two specialists and verify their total | Both specialists returned their extracted counts and the browser displayed 12 + 34 = 46. |
| Stage a coding change for review | The candidate patch opened in the browser diff pane and showed the greeting change from `hi` to `hello`. |

A second live, read-only OpenAI trial returned HTTP 429 with
`insufficient_quota`. The browser explained the billing or quota blocker and
retained the original prompt. The scripted cases verify the harness, file
generation and browser workflows. Live answer quality and broader model
compatibility remain unverified. The output inference covers clearly named
files in ordinary requests. An unnamed companion file or a filename only
described in a source document may still need an explicit artifact requirement.

## Repeat a case

Build the runtime and run the fixture in the repository root. Open the printed
loopback URL and send its printed prompt in T3 Code.

```sh
make build
node scripts/harness-field-trials.mjs qbr-pdf-to-memo
node scripts/harness-field-trials.mjs scenario-model-workbook
node scripts/harness-field-trials.mjs scenario-model-workbook 32768
node scripts/harness-field-trials.mjs scenario-model-workbook --omit recommendation.md
node scripts/harness-field-trials.mjs interview-synthesis
node scripts/harness-field-trials.mjs stakeholder-pack
node scripts/harness-field-trials.mjs downloads-batch-rename
node scripts/harness-field-trials.mjs deck-update
node scripts/harness-field-trials.mjs long-source 32768
node scripts/harness-field-trials.mjs long-source 65536
node scripts/harness-field-trials.mjs long-source 131072
```

Each fixture starts one isolated profile. Stop it with Ctrl+C when done. The
specialist and coding prompts are available in the separate
`node scripts/harness-browser-fixture.mjs --journeys` fixture.
