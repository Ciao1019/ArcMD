# Privacy & Telemetry

[简体中文](telemetry.md) · English

ArcMD is a local-first Markdown editor. Your documents, cards, databases, whiteboards, and notes are **stored only in your own local folders** and are never uploaded to any statistics or crash server.

To see which versions, platforms, and features are in use, and to find crashes, ArcMD sends four kinds of minimal reports. They are on by default, and each can be turned off.

## 1. What is sent, and what controls it

| Report | Endpoint | Identifier | Setting | Notes |
| --- | --- | --- | --- | --- |
| **Anonymous usage statistics** | `POST /api/v1/usage` | Random `install_id` (UUID v4) | Settings › Privacy › **Send Anonymous Usage Statistics** | At most one summary per device per UTC day. Fields are listed below. |
| **Anonymous active ping** | `POST /api/v1/ping` | **No ID** | Settings › General › Update › **Check for Updates Automatically** | Sent at most once a day with the background update check. Contains only `os`, `app_version`, and the `d`/`w`/`m` period flags, and is used to check how much the statistics cover. |
| **Opt-out count** | `POST /api/v1/optout` | **No ID** | Sent when either of the two settings above is turned off, at most once per setting | Contains the setting's name (`usage` / `auto_check`), install age (`new` / `old` / `unknown`), version, and OS. If usage statistics were turned off first, turning off update checks later sends nothing. |
| **Crash reports** | `POST /api/v1/crash` | Separate random `crash_id`, unrelated to `install_id` | Settings › Privacy › **Send Crash Reports** | Sent silently on the next launch after a Go panic or fatal error. Fields are listed below. |

### Every field in usage statistics

| Field | Content |
| --- | --- |
| `day` | UTC date |
| `install_id` | Random install ID |
| `install_kind` | Whether this is a new install: `fresh` / `existing` |
| `app_version`, `os`, `arch` | ArcMD version, operating system, CPU architecture |
| `locale` | Interface language |
| `update_mode` | How ArcMD is updated: `self` / `appimage` / `package` / `other` |
| `launches` | How often the desktop app, command line, and MCP server were started (as a range) |
| `active_time` | Time in use that day: `<5m` / `5-30m` / `30-120m` / `120m+` |
| `spaces` | Number of spaces: `1` / `2-3` / `4-10` / `11+` |
| `docs` | Number of documents in the largest space: `<20` / `20-99` / `100-499` / `500-1999` / `2000+` |
| `ai_provider` | Category of AI provider: `none` / `openai` / `deepseek` / `openrouter` / `ollama` / `anthropic` / `local_agent` / `custom`. Never the address, model name, or key. |
| `plugins` | Which official plugins (cloud sync, image host) are enabled. Other plugins are not included. |
| `features` | How often each of 50 fixed features was used (as a range). The list is in [contract.go](../internal/telemetry/contract.go). |

Counts are always sent as `1` / `2-5` / `6-20` / `21+`, never as exact numbers.

### Every field in crash reports

| Field | Content |
| --- | --- |
| `crash_id` | Separate random ID |
| `day` | UTC date of the crash |
| `app_version`, `os`, `arch` | ArcMD version, operating system, CPU architecture |
| `os_version` | Operating system version number |
| `display` | Linux only: `x11` / `wayland` |
| `kind`, `message` | Type of crash and a fixed error code, never the original error text |
| `frames` | Where it happened: function names, relative source paths, and line numbers in ArcMD and the libraries it uses. Never a path on your computer. |
| `ops` | Names of the last 20 actions before the crash, such as `open_doc`, taken from 16 fixed names |

ArcMD's other network access is set up or started by you:
- **Checking and downloading GitHub Releases**: controlled by the automatic update check and background download settings.
- **Plugin catalog and official plugin downloads**: when you open the plugin market or turn on automatic updates for official plugins.
- **AI, Git remotes, and the cloud sync plugin**: only after you enter a server address or credentials.

## 2. What is never collected

ArcMD never reports or records:
- Document content, titles, file names, local paths, space names, or tag names
- Search queries, wiki link targets, AI questions, or AI answers
- User names, email addresses, machine names, MAC addresses, hardware serial numbers, or account information
- Client IP addresses (the collection gateway keeps no access or error logs; a hashed IP is held only in memory for same-day rate limiting and is never written to disk)

## 3. Seeing the data and turning it off

1. **See the exact JSON**
   - Desktop: **Settings › Privacy › Pending Anonymous Telemetry Data › View…**. The preview and the HTTP request body come from the same encoder and are byte-for-byte identical.
   - Command line: `arcmd telemetry status` (add `--json` if needed).
2. **Turn it off and delete the local ID**
   - Desktop: turn off **Send Anonymous Usage Statistics** or **Send Crash Reports** in **Settings › Privacy**, and **Check for Updates Automatically** in **Settings › General › Update**.
   - Command line: `arcmd telemetry off` turns off usage statistics and crash reports at once and deletes `telemetry.json`, `install_id`, `crash_id`, and the queue. Add `--all` to also turn off automatic update checks and the daily ping.
   - **Turning off deletes the data**: turning off usage statistics deletes `telemetry.json` and `install_id` at once. Turning them on again creates a new random ID marked `existing`, so it is not counted as a new install. Turning off crash reports deletes unsent crash files, `crash_id`, and `crash-session.jsonl` at once.
   - **Running processes follow**: once usage statistics are off, an `arcmd mcp` that is still running also stops recording and sending.
   - **Nothing is sent when settings cannot be read**: if `prefs.json` is damaged or comes from a newer version, ArcMD cannot tell whether you turned statistics off, so it sends no usage statistics, crash reports, or pings until the file can be read.
3. **Environment variables, development, and tests**
   - `ARCMD_TELEMETRY=off`, `DO_NOT_TRACK=1`, or `CI=true` turns off all four reports.
   - `go test`, development builds, and isolated folders set with `ARCMD_HOME` do not send data to the production server by default.

## 4. How long the server keeps data

- **Usage details (with the random `install_id`)**: at most **180 days**, then deleted automatically. Only daily totals without an ID are kept.
- **Crash samples (with the separate `crash_id`)**: at most **90 days**, then deleted automatically.
- **Encrypted database backups**: local and off-site backups are managed separately and expire after at most **14 days**.
