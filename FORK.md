# About this fork

This is a modified version of [OpenPost](https://github.com/getopenpost/openpost), first changed on 27 December 2026. It is not run or endorsed by the OpenPost project. Like OpenPost, it is licensed under [AGPL-3.0-only](./LICENSE).

The `custom` branch is the latest OpenPost release plus these changes:

- Workflow AI text steps can set their own model, reasoning effort, output limit and timeout (up to 300 seconds).
- Workflow AI decisions and routers can set a timeout (up to 150 seconds).
- Workflow HTTP steps can wait up to 300 seconds.
- Instagram photos, carousels and Reels can carry a caption poll when the account is connected through Facebook Login.
- The account menu links to this source code.
