# TaskForge · single Windows host

```mermaid
flowchart TD
 Slack[Automation DM] <--> Gateway[Go Socket Mode gateway]
 Dashboard[TypeScript and React] <--> API[Loopback HTTP]
 API --> Queue
 Gateway --> Queue[SQLite task queue]
 Queue --> Checkout[GitHub clone or registered project]
 Checkout --> Agent[Codex exec or resume]
 Agent --> History
 Queue --> Plan[OpenAI Codex or Responses API]
 Plan --> Policy[Go action validator]
 Queue --> Policy
 Policy --> Runner[Python file runner]
 Runner --> Review[Preview and digest]
 Review --> Confirm[Dashboard or Slack approval]
 Confirm --> Runner
 Runner --> Receipt[Hash verification]
 Receipt --> History[Task history and Slack outbox]
 History --> Gateway
 History --> API
```

Windows Task Scheduler checks the local service each minute while the operator is signed in. Go owns the loopback API, Slack socket, job state, approval verification, scheduling and delivery. The dashboard uses a per-process bearer token. Slack uses an outbound connection with workspace, user and DM allowlists. Event IDs map to deterministic task keys. A thread retains the project assignment. The file planner receives the current request and project ID only. Coding turns read project files and can resume their own context. There is no cross-device transport.

Two projects can progress concurrently with one running operation per project. Ten outstanding jobs are allowed. The file planner has a 100 second deadline and the runner has 20 seconds. Codex runs ephemeral and read-only with shell tools and web search disabled. Alternatively, an API key selects structured Responses. Neither provider receives the Slack tokens in the request. Go validates a single supported operation. The Python runner enforces project roots, relative paths, file types, regular files, size and exact replacement rules. Raw model commands cannot run through this protocol.

Edits need a matching preview, approval digest, registered root, before hash and proposed result. Approval expires after ten minutes. The runner backs up the original before atomic replacement. Go verifies the receipt. Interrupted tasks enter recovery for manual reconciliation. SQLite stores task inputs and outcomes. Slack delivery retries from a local outbox and may duplicate a reply after a crash.

The service runs under the operator's Windows identity. Filesystem checks are application controls. Keep the settings, executable directory and runtime store private. Do not edit mappings while running. The dashboard shows recent history and local downloads. Future hardening includes restricted process identities, stronger path race defenses and retention controls.


## Coding turns

Go normalizes Slack links and validates GitHub owner and repository names. A stable slug plus URL hash selects one local checkout. A new clone goes into a temporary sibling directory with interactive credentials and submodules disabled. The coordinator checks the origin and registers the project in the local JSON registry. Existing working trees are preserved.

Coding runs Codex CLI with project write access, Git metadata read-only and Windows sandbox network access disabled. Tool events produce activity updates, throttled Slack messages, and a 45-second heartbeat. Slack delivery uses a SQLite outbox. Shell output and prompts are excluded from progress messages. The final summary is model-authored and can contain project information. Review it before sharing. Coding outcomes are completed, blocked, partial, failed, cancelled or recovery. They do not carry file-mode integrity guarantees.

Native Codex session IDs persist in SQLite with project ID, source, thread and root fingerprint. The CLI stores conversation data under the signed-in Windows account. A thread can resume after a service restart while its Codex history remains available. Interrupted work requires review before continuing. Dashboard chats use a separate per-project key.
