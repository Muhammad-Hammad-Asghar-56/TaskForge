# TaskForge roadmap

## Available today

- Run a Go coordinator and SQLite queue on a single Windows host.
- Start coding from a Slack DM or the React dashboard and resume a project conversation.
- Clone public GitHub repositories, preserve local changes and report progress.
- Use the Python runner for verified snapshots and reviewed text replacements.

## Planned work

| Area | Acceptance criteria |
| --- | --- |
| Reliability | Exercise reconnects, credential rotation and service interruption. Reconcile interrupted writes without duplicating an edit. |
| Isolation | Separate runner identities, harden path checks against races and test backup restoration. |
| Project management | Make checkout locations configurable and add selectable dashboard conversations. |
| Reviews | Show staged diffs and support optional review before applying coding changes. |
| Operations | Add retention settings, storage limits, model budgets and an emergency stop. |
