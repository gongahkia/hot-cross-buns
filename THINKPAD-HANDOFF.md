# Handoff: Hot Cross Buns (HCB)

You are taking over ongoing work on Hot Cross Buns, a local personal-assistant
agent harness. It has a Go runtime (`cmd/`, `internal/`) and a Node web app
(`web/`). This file covers what was done in the previous session (with Claude
Code, 2026-12-09 to 2026-12-12) and what comes next.

**Start by talking to the user before you change anything.** Open the
conversation with a short summary of where things stand. Then ask the
questions in "Questions for the user" below, and agree an order of work. The
user often talks by voice, so names may come through misheard. When a name
doesn't make sense, ask instead of guessing.

## Rules the user set (still in force)

- Keep `README.txt` and every other README byte-for-byte unchanged. Put
  development or evaluation notes in the relevant `docs/` file.
- Work locally, with the repo's own entry points, tests and UI patterns.
  Keep commits atomic. Push or publish anything (git push, PRs, cloud or
  other sessions) only when the user explicitly asks. The user wants
  everything kept local first.
- Use isolated fixture profiles and synthetic data in tests. Never touch the
  user's real chats, files, schedules, permissions or account settings. Never
  stop or restart the user's own running HCB (the web app on port 4396).
  Use a model login that is already configured. Keep credentials out of
  logs, reports and commits.
- Run tests at low priority (`nice`, and `go test -p 1 -parallel 2` for broad
  Go runs). The machine often runs other projects. Several test files at once
  cause timeouts that look like real failures.
- Commit messages end with a `Co-Authored-By:` line naming the model that
  wrote them.
- Don't build for the sake of building. Recommend first, and build only what
  the user agrees to.

## Repository state at handoff

- Branch `main`. Everything up to `faf306632` is pushed to `origin/main`, and
  CI passes all seven jobs on that commit.
- Two commits are **local only (not pushed)**:
  - `10fed16d6 feat(jobs): record delivered job updates for paired phones`
  - `698623a3d feat(web): push scheduled-job updates to paired phones`
- This file is untracked. Nothing else is uncommitted.
- If you are on a different machine (for example a ThinkPad), those two
  commits aren't on GitHub. Ask the user how to move them. Don't push
  without their say-so.

## Useful commands

- Go tests: `nice go test -count=1 -p 1 -parallel 2 ./...`, or a single package.
- Rebuild the runtime the web tests use: `make runtime` (needs Node 24 on PATH).
- Web tests: `cd web && nice node --test --test-concurrency=2 tests/*.test.mjs`,
  or one file or one `--test-name-pattern` at a time.
- Lint the CI file: `actionlint .github/workflows/ci.yml`.
- CI runs only on a push to main (or a pull request). The jobs are a test
  matrix (ubuntu-24.04, macos-latest), Office, a browser matrix (3 OSes) and
  Windows.
- Leftover test processes: a timed-out web test can leave a
  `hot-cross-buns-runtime local-runtime-service` and a fake `ollama serve`
  running. Their environment points to a deleted `.../T/hcb-web-*` temp
  folder. Stop them only after confirming that (check the environment for
  `HOT_CROSS_BUNS_STATE_DIR=.../T/hcb-web-...`). Left running, they make
  later runs fail.

## What was done this session

All of it is in `git log 175e55dd8..HEAD` (about 76 commits).

1. **Personal-assistant plan** (see `docs/PERSONAL-ASSISTANT-PLAN.md`):
   - mail triggers for any new message;
   - daily memory upkeep with restore;
   - Decline / Allow once / Always allow on every review, with one Allowed
     list (`docs/APPROVALS.md`);
   - a background service on macOS, Linux and Windows;
   - native notifications;
   - phone pairing over a loopback listener meant for `tailscale serve`,
     with Web Push and Home Screen install (`docs/PHONE-ACCESS.md`);
   - Thinking rows for visible model reasoning;
   - ACP agents as the main assistant (`docs/ACP-AGENTS.md`).
2. **Bring-your-own-model brains:**
   - Codex CLI and Pi run as regular model providers through HCB's own
     tool loop.
   - ACP agents (OpenCode, Copilot, Gemini, Qwen, Mistral Vibe) can also be
     the assistant. OpenCode and Copilot passed a live check; the others
     need the user to sign in.
   - Claude Code is helper-only, by policy.
   - Coding workers: Codex, Claude Code, Pi, OpenCode, Gemini, Copilot.
3. **Extensions written by chat:**
   - reviewed and sandboxed;
   - Always allow, scheduled use, updates shown as a diff, rollback;
   - a settings page, diagnostics and example checks before install;
   - declared network hosts (macOS only) and private storage.
4. **Two UX passes over the web app:**
   - Back closes screens;
   - phone composer and tools fit a small screen;
   - clearer Settings, Memory, Usage, Voice and Recovery wording;
   - your own messages on the right;
   - Your details reopen with the saved answers.
   - Notes: `docs/WEB-UX-AUDIT-2026-12.md`.
5. **Logos for 11 connections:** Asana, ClickUp, Trello, Zoom, Calendly,
   Zendesk, HubSpot, Airtable, Box, Figma and Miro (`docs/CONNECTOR-LOGOS.md`).
6. **CI re-enabled and made to pass.** Notes are in `docs/DEVELOPMENT.md`,
   "CI notes".
   - Real fixes:
     - Windows device names (`NUL.txt`) are refused;
     - Windows absolute paths work in previews;
     - Windows chat saves retry instead of failing with "Access is denied";
     - macOS sandboxed processes can reach sockets in granted folders;
     - the detached local-runtime service runs from the state folder;
     - small context windows keep the tools a task needs.
   - Test fixes: macOS `/var` vs `/private/var` paths, settings isolation,
     companion fixtures, a time-of-day flake, runner differences.
   - CI setup: Ubuntu pinned to 24.04, bubblewrap installed before the
     tests, a short Windows temp root.
   - Accepted by the user for now: two tests are skipped on Windows. The
     specialist journey needs a strict sandbox, which Windows lacks; the
     runtime lifecycle test's fixture folder stays locked.
7. **Scheduled-job updates on paired phones** (the two local commits):
   - The Go supervisor writes each delivered job update to
     `<state>/hot-cross-buns/phone-outbox.json`. That happens after the
     Notifications setting, quiet hours and mute rules apply, and each update
     is written once, keeping the latest 50.
   - `web/phone-outbox.mjs` watches that file and pushes new entries to
     paired phones once each. It keeps its place in
     `<web user data>/phone-outbox-cursor.json`.
   - Documented in `docs/PHONE-ACCESS.md`.
   - Tests that pass:
     - `TestJobNotificationWritesThePhoneOutboxOnce`;
     - `web/tests/phone-outbox.test.mjs`;
     - both "a paired phone …" journeys in `web/tests/work-journeys.test.mjs`.

## What to work on next (agree the order with the user)

1. **Verify the two local commits on a quiet machine.**
   - One full web-suite run on a loaded machine had 6 failures, so far not
     shown to be unrelated to the change: local-server discovery, runtime
     lifecycle, attachment previews, correctable review, and the coding and
     pdf journeys. Most hit their time limits, and leftover runtime
     processes from a timed-out run were alive.
   - Check for leftover processes, rebuild the runtime, then run the full web
     suite and `go test ./cmd/hot-cross-buns`.
   - Fix anything this change caused.
   - Ask the user before pushing.
2. **Runtime service outliving its test.** A detached `local-runtime-service`
   from a timed-out test kept running for 34+ minutes, past its 2-minute
   idle exit, together with a fake `ollama serve`. Find out whether that only
   happens when a test dies before `runtime_stop` (then improve test cleanup),
   or whether the service can leak in real use. It may be the same cause as
   the Windows lifecycle-test lock. Low priority unless it affects real use.
3. **The competitive audit the user actually asked for (main open item).**
   Audit HCB against three personal assistants:
   - **Meta Muse** (launched Sep 2026). It acts on the web and in apps
     (booking, shopping, forms, calendar), runs in the background,
     contacts you first, keeps reminders and memory, creates PDFs,
     spreadsheets and documents, and tracks finances and fitness. You reach
     it through its app, on desktop, in WhatsApp and by voice. Free, then
     $20 or $100 a month.
   - **Anthropic Claude Duet** (research preview, Oct 2026). It checks
     connected email and calendar every few hours and messages first, sends
     a morning briefing, takes delegated tasks (scheduling, forecasts, web
     apps), and has its own VM and browser. It asks before sending,
     paying, signing or deleting. Included with Claude Pro, Max and Ultra.
   - **OpenAI Dots** (Sep 2026; in ChatGPT Plus since Dec 2026). Each Dot
     has its own cloud computer and browser and 10,000+ connectors. It
     watches for matches and alerts you, and has memory. You reach it in
     ChatGPT, Slack, iMessage/RCS, CarPlay and by phone call. Wallet
     purchases need approval, it signs in with a password manager, and an
     activity view lets you stop tasks. Its own email addresses are coming.
   - Constraints the user accepts: HCB runs on their laptop, and the phone
     reaches it over Tailscale. Score features and **likely adoption**,
     given that the value proposition is using models and subscriptions
     people already have.
   - Note that Duet and Dots are already included in subscriptions people
     pay for, so "use what you already pay for" is not unique on its own.
   - HCB's distinct edges: it works on the user's own files, apps and coding
     agents; free choice of model, including local ones; extensions it
     writes itself; privacy.
   - Gaps to weigh, without assuming they should be built:
     - phone reach only while the laptop is awake;
     - no messaging channels (WhatsApp, iMessage, Slack); the user earlier
       chose not to add them;
     - setup effort (install, model setup, Tailscale);
     - no purchases or password-manager sign-in;
     - proactive checks have to be set up, where Duet does them by default.
   - HCB facts already checked:
     - 56 branded connections plus MCP;
     - browser control and voice;
     - schedules, watches, mail triggers and an attention digest;
     - Office file output;
     - Decline / Allow once / Always allow approvals;
     - phone pairing with Web Push.
   - Deliver a recommendation, and discuss it with the user before building.
4. **Smaller known items** (only if the user wants them):
   - fall back to the selected model when a routed worker fails;
   - extension network access on Linux;
   - a real-phone check of push over Tailscale (Tailscale isn't installed on
     the Mac yet; this needs the user);
   - Gemini, Qwen and Vibe sign-ins for ACP (the user's action).

## Questions for the user

Ask these at the start:

1. Should the two local phone-notification commits be verified and pushed
   first, or kept local for now?
2. For the audit: what form do you want it in (a short chat summary, a
   `docs/` file, or both)? Are there specific features of Muse, Duet or Dots
   you care most about?
3. Have your views changed on any gap: messaging channels, purchases,
   default proactive checks, easier setup?
4. Is this a different machine from the MacBook the work was done on? If so,
   how should the two unpushed commits get here?

## Sources for the competitor notes

- Meta Muse: https://ai.meta.com/muse/ , https://www.kdnuggets.com/meta-muse-explained-what-it-is-how-it-works-and-what-it-can-do , https://apps.apple.com/us/app/muse-from-meta/id6760173601
- Claude Duet: https://fortune.com/2026/10/23/anthropic-joins-meta-and-openais-personal-ai-assistant-race-with-duet/ , https://www.cbsnews.com/news/anthropic-claude-duet-personal-ai-agentsuggest-a-e/ , https://www.engadget.com/2300253/how-to-use-claude-duet/
- OpenAI Dots: https://openai.com/index/introducing-dots/ , https://openai.com/index/bringing-dots-to-more-people-in-chatgpt/ , https://techcrunch.com/2026/12/02/openai-rolls-out-dots-agent-to-chatgpt-plus/

The competitor details come mostly from news coverage and secondary
write-ups, so check them against the official pages before relying on them.
