# About this fork

This is a modified version of [OpenPost](https://github.com/getopenpost/openpost), first changed on 27 December 2026. It is not run or endorsed by the OpenPost project. Like OpenPost, it is licensed under [AGPL-3.0-only](./LICENSE).

The `custom` branch is the latest OpenPost release plus these changes:

- Workflow AI text steps can set their own model, reasoning effort, output limit and timeout (up to 300 seconds).
- Workflow AI decisions and routers can set a timeout (up to 150 seconds).
- Workflow HTTP steps can wait up to 300 seconds.
- A Repeat step runs other steps again until a check passes, for up to five rounds (`repeat*.go`, `repeat*.ts`, `repeat-fields.svelte`, `redo-fields.svelte`).
- A Save idea step keeps a result on the Ideas page, where Videos lists scripts apart from notes. It can delete its ideas after some days, counted from when each was saved (`workflow_ideas.go`, `save-idea.ts`, `save-target.svelte`).
- A Python step runs scripts with PyPI packages in a separate container (`pythonrunner/`, `pythonpackages/`, `deploy/python-runner/`, `fork-python-runner.yml`).
- Workflow AI calls get an estimated cost from public list prices, fetched daily from models.dev, or from your own prices (`aiprices/`, `ai_cost.go`, `AIPrices.svelte`).
- The workflow editor wraps steps into rows, docks settings beside the canvas, edits several steps at once and shows a run on the same canvas (`canvas-*.ts`, `wire*`, `run-view.ts`, `run-history.svelte`, `selection-panel.svelte`).
- Instagram photos, carousels and Reels can carry a caption poll when the account is connected through Facebook Login.
- When YouTube refuses a custom thumbnail because the channel is not phone-verified, the post counts as published with a warning, and its playlist, translations and captions are still added.
- Instagram posts are measured every hour for a week, then daily up to 30 days, with watch time, skip rate and wider totals for reels. The post page charts the growth (`instagram_reel_insights.go`, `post_growth.go`, `post-growth.*`).
- The post page shows the votes of an Instagram poll that OpenPost published, read together with the post's numbers (`instagram_poll_results.go`, `post_polls.go`, `post-polls.*`).
- AI can answer new Instagram comments, set per post with workspace defaults: context, model, and whether replies wait for approval (`comment_reply_*.go`, `comment_replies.go`, `comment-replies/`).
- The account menu links to this source code.

## Releases

Notes for fork releases are in [`docs/fork/`](docs/fork/). Fork tags start with `fork-`, so they never collide with an OpenPost version.

## Database

Fork migrations are numbered from `9001`, so they never collide with a new OpenPost migration. They only add to the schema.

## Daily updates

`.github/workflows/fork-daily.yml` merges the latest OpenPost release each night, runs every check and then publishes `ghcr.io/foxy17/openpost:stable` for ARM servers. A clean merge uses no AI.

If the merge conflicts or a check fails after it, GitHub Copilot tries one small fix. `.github/fork/check-fix.sh` refuses fixes that are large, touch files without a conflict, change tests, migrations, dependencies or workflows, or remove a fork feature's tests. An accepted fix must pass every check again before anything is published. In all other cases, and for a new major version, nothing is published and the workflow asks a person.

Copilot uses the `COPILOT_GITHUB_TOKEN` secret, a token that can only send Copilot requests. It expires on 27 March 2027.
