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

## Second pass

| Finding | Change |
| --- | --- |
| Usage read "Today, UTC", so "Today" showed 0 until 08:00 in Singapore | Usage days stay in UTC so a time-zone change cannot reset the daily allowance. The screen now says when counts start again in your own time, for example "Counts start again at 8:00 each day, your time". |
| Reopening "Your details" read like first-time setup, with empty fields | Answers saved through the form are filled in, and the buttons read Save and Cancel. A detail remembered from chat in your own words, such as "Call me Sam.", shows as a "Remembered: …" hint instead, so saving does not reword it. |
| Memory & privacy used technical terms, put Device sync first and its controls last | The summary of what it knows comes first, then the switches, then plain-titled explanations ("Summarising memories", "Tidying up", "Learning from chats"). Device sync moved to the end. |
| Your own messages were grey and left-aligned, with large gaps between turns | Your messages sit on the right in a soft block. Turns are closer together. |
| Copy, reply and react icons showed under every message on phone | On touch screens only the latest message shows them. A tap on any other message reveals its icons. |
| Web search showed "Credential source: launch environment" | Now "Search key", with values such as "None yet" or "Saved on this computer". |
| Recovery opened a screen titled "Task details" | Titled "Recovery". |
| Models and Voice models overlapped in Settings | Models is for the chat model and providers; the voice entry is now "Voice". |

## Still open

- "Your details" still opens in the chat area rather than as a screen like the other settings.

## Connector logos

Asana, ClickUp, Trello, Zoom, Calendly, Zendesk, HubSpot, Airtable, Box, Figma and Miro now show their logos in Connections. See [Connector logo assets](CONNECTOR-LOGOS.md) for the source, processing and checksums.

## Verification

- Back closes the open screen and stays on the app; ✕ followed by Back also stays on the app. Checked in the browser pane at phone size.
- At 375px all composer controls share one row.
- `go test` passed for `./internal/workrun`, `./internal/workactivity`, and the browser setup and activity tests in `./cmd/hot-cross-buns`. The new tests are `TestWebAccessRuleLabelShowsSiteNames` and `TestBrowserSetupSpeaksToAppUsers`.
- The web rendering and permission rendering tests passed (103 of 103).
- Second pass: `go test` passed for `./internal/workapp`, `./internal/personalization`, `./internal/usage` and `./internal/websearch`, and for the introduction, search and memory tests in `./cmd/hot-cross-buns`. The new test is `TestReopenedIntroductionReturnsSavedAnswers`. The full web suite had 331 passes and 4 failures. The memory wording test was updated, and the 4 failures were already failing before this work (team routing, the CSP check, the `/private/var` path and the exports context size).
- Checked in the app: the phone layout with your messages on the right and tap-to-reveal icons; the order of the Memory screen; Your details with Save and Cancel and a remembered-name hint; the Usage turnover line; the Recovery title; and the Search key wording.
