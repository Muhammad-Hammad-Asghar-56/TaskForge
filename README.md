# TaskForge

Run OpenAI Codex on a Windows PC from a Slack conversation or a local dashboard. TaskForge queues work by project, remembers the Codex session for each thread, and reports progress as commands run.

[Quick start](#quick-start) · [Slack setup](#connect-slack) · [Architecture](docs/ARCHITECTURE.md) · [Runner protocol](contracts/README.md) · [Roadmap](docs/IMPLEMENTATION-PLAN.md)

![TaskForge dashboard showing a verified file snapshot in the Alpha test fixture](docs/taskforge.png)

## Choose a workflow

| Mode | What happens | When files change |
| --- | --- | --- |
| Get file | Copies a file and checks its SHA-256 hash | The source stays unchanged |
| Edit file | Previews one exact text replacement and backs up the original | After you approve the preview within ten minutes |
| AI plan | Converts a natural-language request into a single supported file operation | Edits follow the same approval process |
| Code | Runs Codex in the project workspace to inspect code, edit files and run tests | **Immediately, without per-edit approval** |

## Quick start

Use Windows with Git, PowerShell, Go, Python and Node.js with npm on your PATH. The tested versions are Go 1.27, Python 3.15 and Node.js 24. The local file tools work without Slack or OpenAI credentials.

```powershell
git clone https://github.com/Muhammad-Hammad-Asghar-56/TaskForge.git
Set-Location TaskForge
.\build.ps1
& ".\Open TaskForge.cmd"
```

The build compiles the Go service, installs the locked dashboard dependencies, builds React and runs isolated integration tests. The launcher opens an authenticated dashboard at `127.0.0.1:8792`. Use the launcher again after a service restart.

1. Select **Project Alpha** and **Get file**. Leave the path as `brief.txt`.
2. Click **Create snapshot**. Check the timeline and download the verified copy.
3. Try **Edit file** and review the proposed replacement. Cancel to preserve the fixture.

For **Code** and the default **AI plan** provider, install the [OpenAI Codex CLI](https://developers.openai.com/codex/cli/) and sign in under the same Windows account. Check access with `codex login status`. An optional `OPENAI_API_KEY` selects the separately billed Responses API for file planning. Set `OPENAI_MODEL` to choose the API model. Coding uses the local Codex CLI.

## Connect Slack

1. Create a Slack app for your workspace. Enable Socket Mode and generate an app token with `connections:write`.
2. Add bot scopes `im:history` and `chat:write`. Subscribe to the bot event `message.im`, enable messaging in App Home, and install the app to your workspace.
3. After the first local launch, copy the template once with `Copy-Item settings.example.json .runtime/settings.json`. Keep the file private.
4. Set `SLACK_APP_TOKEN` and `SLACK_BOT_TOKEN`. Set `SLACK_TEAM`, `SLACK_USER` and `SLACK_DM` to the workspace, authorized member and direct-message channel IDs. Use IDs, not display names. Set `SLACK_ENABLED` to the string `"true"`.
5. Restart TaskForge. Check for **Slack Connected** in the dashboard, then send the bot `alpha Get a snapshot of brief.txt`.

### Start a coding task

Send a public GitHub URL and your instructions in one direct message. Replace the placeholders with a repository you trust.

```text
https://github.com/OWNER/REPOSITORY
Add validation to the registration form and run the relevant tests.
```

TaskForge creates a local checkout and replies with the project ID. The current Windows implementation requires a writable `D:/Work/WFH-V2-Projects` directory for automatic clones. Reusing a URL preserves local changes and does not pull upstream updates. If checkout fails, correct access and reply `retry` in the thread.

- Reply in the same thread to continue the session. A new top-level DM starts a separate conversation on the same project files.
- Use `PROJECT_ID code REQUEST` for an existing project or `PROJECT_ID file REQUEST` for a reviewed file operation.
- Reply `stop` to request cancellation of the oldest active coding turn in that thread. Inspect local changes before resuming.

## Operation and privacy

The Go coordinator runs up to two projects concurrently by default. One operation runs per project. The Python runner handles bounded file operations. SQLite stores history and pending Slack notifications. The TypeScript dashboard connects over loopback.

Open **TaskForge Logs.cmd** for activity or run `python logs.py --once`. For optional sign-in startup, run `.\install-startup.ps1`. The scheduled task checks the service every minute while signed in. Disable it and drain active work before stopping `taskforge.exe` for maintenance.

Keep `.runtime/` private. It contains tokens, session URLs, task text, project mappings, snapshots and backups. Keep real checkouts outside this repository. Only the synthetic Alpha and Beta fixtures ship with the framework.

Use trusted repositories and review changes before publishing. The runner uses your Windows account. Codex shell network access is disabled, so install dependencies locally first. Coding turns have a 30-minute limit after checkout. Slack receives model-generated summaries that may contain project information. TaskForge does not automatically push or deploy changes.

## Tests

```powershell
Set-Location orchestrator
go test ./...
go vet ./...
Set-Location ..
python tests/integration.py
```

With the service running and Edge installed, run `node smoke.mjs` from `dashboard` to check the fixture workflow. The screenshot stays in `.runtime/`. The optional `tests/live_plan.py`, `dashboard/ai-smoke.mjs` and Go test with `WFH_LIVE_TEST=yes` use live model calls.
