---
title: Checkpoints
description: Jump to a known-good copy of the project if you fall behind or break something.
---

The repo ships a numbered folder for each checkpoint, holding the completed code up to the **end** of that checkpoint. If your own copy gets into a bad state, you don't have to debug it under time pressure: copy your `.env` into the next checkpoint folder, install, and keep going from there.

| Checkpoint | Folder |
| --- | --- |
| 0 · Clone the insecure v1 | `0_mcp-server/` |

:::note
More folders appear here as the workshop build progresses, one per checkpoint. You spend the workshop evolving your own copy; these are a safety net, not a place to edit.
:::

```sh
cd 1_<next-checkpoint>     # the folder for the checkpoint you're moving into
cp ../0_mcp-server/.env .  # bring your environment values along
npm install
npm run dev
```

Grab an instructor if you'd rather get your own code unstuck. That's often the faster fix, and the bug is usually the lesson.
