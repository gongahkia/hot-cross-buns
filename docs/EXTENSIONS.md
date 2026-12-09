# Extensions

**Interface status:** Hot Cross Buns runs as a local browser app (`make run`). Shell examples below are source-checkout developer operations with an explicit internal opt-in; see [development instructions](DEVELOPMENT.md). They do not install or enable a public CLI.

Hot Cross Buns extensions add reusable prompt guidance, skills, and optional executable
tools to native Hot Cross Buns runs. There is one lifecycle:

```sh
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension install /path/to/extension
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension install https://github.com/example/review-helper.git
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension list
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension disable extension-id
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension enable extension-id
HOT_CROSS_BUNS_INTERNAL_COMMANDS=1 go run ./cmd/hot-cross-buns extension remove extension-id --yes
```

Installed bundles live below `$XDG_DATA_HOME/hot-cross-buns/extensions/` (or
`~/.local/share/hot-cross-buns/extensions/`). The non-secret enabled state is in the
single Hot Cross Buns configuration file, `$XDG_CONFIG_HOME/hot-cross-buns/config.json`. An
installation is enabled immediately; replacement requires `--replace`, and
removal requires `--yes`.

`install` accepts a local directory or an explicit `https`, `ssh`, or `git@`
repository URL. Git sources are cloned shallowly only for that explicit
installation; re-run the same command with `--replace` to update an installed
package. Hot Cross Buns never refreshes executable extension code in the background.

## Project extensions and trust

A repository can keep extensions at:

```text
.hot-cross-buns/extensions/<extension-id>/hot-cross-buns-extension.json
```

They do nothing until the developer runs `hot-cross-buns extension trust` from that Git
checkout. Trust records the canonical repository path and a SHA-256 hash of the
entire extension bundle: any manifest, prompt, executable, helper, or file-mode
change disables the project bundle until it is reviewed and trusted again. Use
`hot-cross-buns extension status` to inspect that state and `hot-cross-buns extension untrust` to
revoke it. This is deliberate: cloning or opening a repository must not make
its files executable merely because Hot Cross Buns starts a task there.

## Manifest

Every bundle has a `hot-cross-buns-extension.json` file:

```json
{
  "version": 1,
  "id": "review-helper",
  "name": "Review helper",
  "skills": ["skills/review.md"],
  "prompts": ["prompts/team-style.md"],
  "commands": [
    {
      "name": "focused_review",
      "description": "Load the focused review prompt into the composer.",
      "prompt": "prompts/focused-review.md"
    }
  ],
  "ui": [
    {
      "id": "review_checklist",
      "slot": "review",
      "title": "Team review checklist",
      "description": "Check exported API impact and regression coverage.",
      "prompt": "prompts/review-checklist.md"
    }
  ],
  "tools": [
    {
      "name": "lookup",
      "description": "Look up a reviewed internal convention.",
      "parameters": {
        "type": "object",
        "additionalProperties": false,
        "required": ["topic"],
        "properties": {"topic": {"type": "string"}}
      },
      "command": ["bin/lookup"],
      "timeout_seconds": 30
    }
  ]
}
```

IDs use lower-case letters, digits, and hyphens. Resource and command paths
are exact relative paths—no globs, absolute paths, symlinks, implicit startup
hooks, or shell command strings are accepted. Skill and prompt files must be
`.md` or `.txt` files. Hot Cross Buns places their contents in the native model’s system
guidance with the extension ID shown.

Extension tools are available only in Execute mode and appear to the model as
`extension_<extension-id>_<tool-name>`. Their declared parameter schema is
passed through to the direct model adapter.

Legacy extension-command prompt metadata is still parsed for installed-bundle
compatibility, but the main Hot Cross Buns TUI does not add extension-specific commands
to its composer. A future Work-native prompt template must enter through the
same visible main-Hot Cross Buns send boundary; it must not revive a Code-only palette.

## Retired Code UI metadata

The extension schema may contain up to sixteen static `ui` cards for backward
compatibility with the retired Code frontend. The main Hot Cross Buns TUI deliberately
does not render those cards or expose the old `/extensions` and review-panel
entry points. Installed bundles therefore cannot add user-facing UI today.

This remains deliberately unlike a plugin webview API: manifests cannot supply
JavaScript, CSS, arbitrary key handlers, HTTP routes, subprocesses, or dynamic
rendering code. Executable behavior continues to require an explicit `tools`
declaration, existing bundle trust, a per-run `extension` grant to internal
Code, and the sandboxed, approval-gated sidecar boundary.

## Sidecar tool protocol

An executable tool receives one JSON object on standard input and emits exactly
one JSON object on standard output. Hot Cross Buns invokes the command with argv, never
a shell, from the isolated worktree. A representative request is:

```json
{
  "version": 1,
  "method": "tool",
  "extension": "review-helper",
  "tool": "lookup",
  "arguments": {"topic": "migrations"},
  "repository": "/path/to/isolated-worktree",
  "worktree": "/path/to/isolated-worktree"
}
```

The required response is:

```json
{"content":"Use a reversible migration and test downgrade behavior."}
```

Tool responses are limited to 64 KiB and commands to two minutes (or a shorter
manifest timeout). Every model-requested sidecar invocation requires the same
allow-once, allow-this-exact-tool, or deny approval used for trusted MCP tools.
The executable runs under the native run's strict sandbox, filesystem roots,
filtered environment, and network mode; `--sandbox off` remains the explicit
host-access escape hatch for the entire run. A malformed response, nonzero
exit, timeout, or post-load bundle change fails the tool call visibly.

## Trust boundary

An executable extension is code selected by the developer. Global extensions
require an explicit local install; project extensions require explicit
hash-pinned trust. Neither bypasses the native run's process sandbox or the
per-tool developer approval boundary. Extension sidecars can write only where
the run sandbox already permits writes; any resulting worktree change remains
subject to Hot Cross Buns's final diff, verifier, and explicit patch handoff review.
Hot Cross Buns rejects symlinks and non-regular files in every extension bundle, and
rehashes a bundle before reading its guidance or launching its sidecar.

## Chat-created extensions

Hot Cross Buns can write its own extensions from a normal chat, in the spirit of
a self-extending harness. Asking, for example, "make yourself an extension
called word-tools with a python tool word_count" leads the chat model to call
`hot_cross_buns_app_update` with `setting: "extension_setup"`
(`action: create|update|rollback|enable|disable|remove`).
`hot_cross_buns_app_inspect` with topic `extensions` lists what is installed:
each extension's tools, which tools are always allowed, the previous version's
hash if one is kept, and the current files so the model can edit them.

Creation follows the existing extension lifecycle. Nothing is installed until
the user approves:

1. HCB writes a draft bundle to a temporary directory. The bundle holds the
   manifest, `prompts/instructions.md` and one `tools/<name>.<py|js|sh>` script
   per tool. HCB adds the interpreter line itself (`python3`, `node` or `sh`).
2. `Store.PrepareSource` hashes the draft. The inline approval card shows every
   file verbatim and the bundle SHA-256.
3. If the user declines, the prepared copy is discarded. If they approve,
   `CommitPrepared` installs exactly the reviewed bytes, and the extension is
   enabled in the profile settings. `create` refuses an id that is already
   installed and points the model to `update`.
4. `enable`, `disable` and `remove` each go through the same review card.

Each tool may carry up to three `examples` (`{arguments, expect?}`). The
review card lists them. After the user approves, and before anything is
installed, HCB runs them against the staged bundle under the same sandbox as
a real call, with an empty temporary folder as the workspace. A failing
example, or a result that does not contain `expect`, installs nothing and
discards the staged copy. The error goes back to the model with the
diagnostics below so it can fix the tool and send it for review again.

The request value is capped at 16 KiB, the existing app-update limit. Ids must
match `^[a-z0-9][a-z0-9-]{0,47}$`.

### Changing and rolling back

`update` takes the complete new definition of an installed extension. The
review card shows a line diff for each changed or removed file, the full text
of added files, and the names of unchanged files, plus the old and new bundle
hashes. An update with no change is refused.

When a replacement is committed, the store moves the installed bundle to
`<store>/.previous/<id>` instead of deleting it. Only the most recent previous
version is kept. Dot-prefixed entries are never listed or loaded.

`rollback` shows the diff back to that previous version. Applying it swaps the
two bundles, so rolling back again restores the newer one. The previous
bundle must still match the hash shown in the review. `remove` deletes the
previous version too.

### Using an installed extension

The guidance of each enabled global extension is appended to the system
prompt. That guidance is labelled as user-reviewed and cannot widen
permissions. Each tool is exposed as `extension_<id>_<tool>`. Up to sixteen
are listed up front, not deferred behind `discover_tools`; the rest are found
on demand.

A tool runs only when the user has allowed that exact tool of the installed
bundle:

- In foreground chat, the user sees an inline "Run extension tool" card with
  the exact arguments. The choices are Decline, Allow once and **Always allow
  this tool**. If they decline, the model gets a refusal as the tool result.
- Always allow saves a grant in
  `<state>/hot-cross-buns/extension-permissions/permissions.json`. A grant
  names the extension id, the bundle SHA-256 and the tool. Any change to the
  extension's files changes the hash, so the tool asks again. `update`,
  `rollback`, `disable` and `remove` drop the extension's grants.
- Scheduled tasks and other background runs are offered only always-allowed
  tools. A tool that needs review is not offered there.

The sidecar uses the protocol above under `sandbox.DefaultPolicy()`: no
network, and no writes to the user's files. Only stdout is parsed as the JSON
response. Stderr (for example macOS `xcrun` shim warnings) is kept separately
and appears only in failure messages.

### Debugging failures

A failed tool call returns a structured error (`extension.ToolFailure`): the
kind (`timeout`, `exit`, `bad_response`, `too_large`), the last 20 lines of
stderr, the start of stdout and a hint for the likely fix. Hints cover
response-format errors, missing packages, blocked network access and blocked
file writes. macOS interpreter-shim cache warnings (`xcrun_db`) are dropped,
because sandboxed runs print them every time.

Each failed call in a run is also kept in
`<state>/hot-cross-buns/extension-permissions/failures.json`. That covers
the 20 most recent per extension, with arguments clipped to 500 bytes and
errors to 4,000. The log stays on this device. Cancelled calls are not
recorded.

### Settings → Extensions

The settings page (`/extensions`, also "open extensions" in chat) lists each
installed extension with its state, tool count, always-allowed tools and
recent failures. An extension's page shows:

- its tools and whether each asks or is always allowed;
- the installed and previous version hashes, and which files differ;
- its instructions;
- its recent failures.

Its actions are Enable or Disable, Stop always allowing a tool, Roll back to
the previous version, Clear failure history and Remove. Every action carries
the bundle hash the page was showing. If the extension changed in the
meantime, the action is refused and the user is asked to open it again.

### Known limits

- The onboarding conversation (`desktop.introduction` not finished) is a
  separate path and does not see extension tools.
- Tools cannot use the network or keep their own data between calls.
- The sandbox resolves real paths. Tests that place the data directory under a
  symlinked temp path (macOS `/var` → `/private/var`) must use
  `filepath.EvalSymlinks` first. The default `~/.local/share` location is not
  affected.
- Scripts should use only the standard library, because there is no network
  access for installing packages.

Live check (isolated profile, `codex-cli/gpt-6-luna`, synthetic data):

1. Chat created `word-tools`, and the review card showed the manifest,
   instructions and Python source with the hash.
2. After approval, a later chat called `extension_word_tools_word_count`.
3. After the per-call approval, the chat answered "4 words, according to
   word_count" for "alpha beta gamma delta".

Live check of always-allow, update and rollback (9 December 2026, fresh
isolated profile, Pi `openai-codex/gpt-5.6-luna`, synthetic text):

1. The first `word_count` call showed Decline, Allow once and Always allow
   this tool. After Always allow, a second request ran with no card.
2. Asked to make the tool also count characters, the model inspected the
   extension and sent `update`. The card showed per-file diffs of the
   manifest, instructions and script, and the hash being replaced.
3. After approval, the next call asked for review again, and returned
   "2 words, 11 characters".
4. Asked to roll back, the model sent `rollback`. After approval, the
   installed bundle was the original and the updated one was kept as the
   previous version.

Live check of the settings page and install checks (9 December 2026, same
profile):

1. "open extensions" opened the page. Word Tools showed as enabled with one
   tool. Its page showed the installed and previous hashes, the three
   differing files, and Disable, Roll back and Remove.
2. Asked for a `page-title` tool that downloads a URL, the model first
   declined, citing the sandbox's lack of network access. Told to try anyway,
   it sent an example for https://example.com, which the review card listed.
3. After approval, the example failed with the Python traceback ending in
   `nodename nor servname`. Nothing was installed. The model reported that
   the tool cannot work without network access.
