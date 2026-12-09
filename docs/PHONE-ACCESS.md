# Phone access

The web app can be used from a phone over a private network. Nothing is
reachable from the internet, and the separate `companion/` server is not
needed.

## How it works

- **Settings → This device → Your phone → Allow phone access** starts a
  second listener on `127.0.0.1:4318` (`web/phone.mjs`). It is off by default.
  The choice is saved in `<web user data>/phone-access.json` and restored on
  start.
- That listener serves the same app, but every request needs a paired-device
  cookie. Without one, pages redirect to `/pair`, and API calls answer 401.
- **Pair a phone** shows an 8-character one-time code. It:
  - expires after 10 minutes;
  - stops working after 5 wrong tries;
  - works only once.

  Pairing sets an `HttpOnly; SameSite=Strict` cookie (`Secure` over HTTPS) that
  lasts a year. Only a SHA-256 hash of the device token is stored.
- Each device remembers the origin it paired from. Later POSTs must come from
  that origin, so the design does not depend on how a proxy rewrites `Host`.
- The device list shows each name and when it was last used, with **Remove**.
  Turning phone access off blocks every paired device until it is turned back
  on.
- **Laptop only:** the phone cannot manage phone access, the background
  service, desktop notifications or a backend reconnect, and it never receives
  the signed `/events/*` hooks. Settings hides those controls on the phone.

## Set up with Tailscale

1. Install Tailscale on the laptop and the phone and sign in to both with the
   same account.
2. On the laptop:

   ```sh
   tailscale serve --bg 4318
   ```

   This gives the laptop a private HTTPS address such as
   `https://laptop.tailnet-name.ts.net` that only your tailnet can reach. Do
   not use `tailscale funnel`, which is public.
3. In Hot Cross Buns on the laptop, turn on **Allow phone access** and choose
   **Pair a phone**.
4. On the phone, open the `https://….ts.net` address, enter the code and a name.
5. Optional: on iOS use Share → Add to Home Screen, and on Android use Install
   app.

For the phone to reach Hot Cross Buns while the app window is closed, also turn
on **Run in the background** (see [BACKGROUND-SERVICE.md](BACKGROUND-SERVICE.md)).

Any other HTTPS reverse proxy that only your devices can reach works the same
way; point it at `http://127.0.0.1:4318`.

## Relation to `companion/`

`companion/` is the older, separately started server with bearer tokens and
per-device enrollment from the command line. The web app now covers its
day-to-day use: conversations, live task progress, stopping work and
approvals.

The companion's optional host-terminal (tmux) access has no web equivalent.
The companion code is left in place, so its README stays unchanged; it can be
removed once nobody needs the tmux path.

## Testing

`web/tests/phone-access.test.mjs` covers code expiry, lockout and single use,
cookie checks, cross-site rejection, the laptop-only actions, removal and
switching off. It runs against the fixture profile with `phonePort: 0`. A real
Tailscale run needs Tailscale installed and was not part of automated testing.
