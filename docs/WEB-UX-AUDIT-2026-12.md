# Browser app UX audit, December 2026

10 December 2026. A walk through every screen of the browser app as a
personal-assistant user would use it, at desktop width and at a 375×812
phone viewport. It ran against an isolated profile on port 4397, with
synthetic workspace notes, an OpenCode ACP agent as the chat model, and no
real chats, files or accounts.

## Fixed in this pass

| Finding | Impact | Change |
| --- | --- | --- |
| Browser or phone Back left the app when a screen (Settings, Memory, Models…) was open over the chat | High on phone: the usual way to dismiss a screen lost the app | `web/public/client.mjs` gives an open screen one history entry. Back closes the screen; closing with ✕ removes the entry. `history` in that module is the prompt history, so this uses `window.history`. |
| On phone the composer controls wrapped to three rows | High: with the status strip, the composer took about a third of the screen | `style.css` keeps the controls on one row below 600px and truncates the model name. |
| A finished task left a "Ready 52s" strip above the composer | Medium: it covered the end of the reply and repeated what the transcript shows | `task-inspector.mjs` hides the strip once a task completes. Failures, stops, approvals and pending proposals still show. |
| Sending while scrolled up left the reply out of view | Medium | Sending jumps to the latest message. |
| Settings named the chat model by its internal id | Medium | Settings uses the picker label, such as "OpenCode · big-pickle". |
| Browser access showed a command-line error next to the Install button | Medium | `browserSetupDetail` turns runtime checks into app wording. A missing runtime needs only the button. |
| Always allow listed full origins (`https://www.…`) | Low | The label shows site names; the stored rule keeps exact origins. |
| A completion check showed a green check beside "Result needs more work" | Low | Reworded to "Checked the draft answer and kept working". |
| Memory upkeep did not say how to bring an archived memory back | Low | The line always ends with how to ask in chat. |

## Checked and left as they are

- One continuous main chat with no "New chat" button. This is by design for a personal assistant.
- The approval card at phone width. Decline, Allow once and Always allow fit on one row, and the reason and the rule text stay readable.
- The Scheduled tasks popover, and the Skills and Extensions empty states.
- Escape in the model picker. An earlier report came from timers throttled by a hidden pane.

## Still open

- Usage counts days in UTC, so "Today" reads 0 for a user east of UTC until 08:00.
- Reopening "Your details" uses onboarding wording, leaves the name empty when memory already holds it, and opens in the chat area.
- Memory & privacy uses technical terms, puts Device sync first, and places its controls at the bottom.
- User messages are grey and left-aligned, so turns are hard to tell apart, and gaps between turns are large.
- Per-message copy, reply and react icons are always visible on phone.
- Web search shows "Credential source: launch environment". Recovery opens a screen titled "Task details". Models and Voice models overlap.

## Verification

- Back closes the open screen and stays on the app; ✕ followed by Back also stays on the app. Checked in the browser pane at phone size.
- At 375px all composer controls share one row.
- `go test` passed for `./internal/workrun`, `./internal/workactivity`, and the browser setup and activity tests in `./cmd/hot-cross-buns`. The new tests are `TestWebAccessRuleLabelShowsSiteNames` and `TestBrowserSetupSpeaksToAppUsers`.
- The web rendering and permission rendering tests passed (103 of 103).
