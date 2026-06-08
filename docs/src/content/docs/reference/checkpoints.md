---
title: Break-glass checkpoints
description: Jump to a known-good branch if you fall behind or break your project.
---

:::caution[Draft]
Branch names are provisional until the workshop repo is built.
:::

Each chapter has a git branch with the completed code up to the **end** of that chapter. If you get stuck or your project gets into a bad state, stash your work and check out the branch for the chapter you're on, then keep going.

| After chapter | Branch |
| --- | --- |
| 1 · Scaffold | `ch1-scaffold` |
| 2 · Configure Keycard | `ch2-configure` |
| 3 · Protect the server | `ch3-protect` |
| 4 · Connect your agent | `ch4-client` |
| 5 · Integrate Linear | `ch5-linear` |
| 6 · Block it with policy | `ch6-policy` |
| Finished | `final` |

```sh
git stash            # set your work aside
git checkout ch3-protect
npm install
```

Grab an instructor if you'd rather get your own code unstuck. That's often the faster fix.
