# Running in the background

Hot Cross Buns can keep running after its window closes, so chat, scheduled
work, connector triggers and notifications stay available. Turn it on in
**Settings → This device → Run in the background**, or from a checkout:

    make service-install   # start at sign-in and now
    make service-status
    make service-remove

`web/service.mjs` installs the existing web host (`web/main.mjs`) as a
per-user service:

| System | Service | Log |
| --- | --- | --- |
| macOS | LaunchAgent `com.hot-cross-buns.web` in `~/Library/LaunchAgents` | `~/Library/Application Support/Hot Cross Buns/logs/service.log` |
| Linux | systemd user unit `hot-cross-buns-web.service` | `journalctl --user -u hot-cross-buns-web.service` |
| Windows | Task Scheduler task "Hot Cross Buns" at logon, running a wrapper script that restarts after a crash | `%APPDATA%\Hot Cross Buns\logs\service.log` |

It runs only while the computer is on and the user is signed in. It listens on
`127.0.0.1` only, like `make run`. The service file carries `PATH` and the
Hot Cross Buns configuration variables so installed agent CLIs (Codex, Pi, …)
are found; it copies no other environment. A second start on the same port
prints the running address instead of failing.

Turning the switch on from a window started with `make run` installs the
service; it takes over once that window's process exits. Turning it off from
the service's own page answers first, then stops the service.

Tests inject `backgroundService` into `startWeb` (see `web/tests/fixture.mjs`)
so they never change the login items of the machine running them.

Verified 9 December 2026 on macOS: the generated plist passes `plutil -lint`;
the host started with a stripped environment and an isolated profile served
its page; a second start reported the running address. Linux and Windows
service files are unit-tested only.
