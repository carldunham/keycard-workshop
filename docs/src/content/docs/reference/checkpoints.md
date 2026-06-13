---
title: Checkpoints
description: Jump to a known-good copy of the project if you fall behind or break something.
---

The repo ships a numbered folder for each checkpoint, holding the completed code as of the **end** of the chapter listed below. If your own copy gets into a bad state, you don't have to debug it under time pressure: copy your `.env` into the checkpoint folder for the chapter you're stuck in, install, and keep going from there.

| Folder | Code as of the end of |
| --- | --- |
| `0_mcp-server/` | Chapter 0 (the insecure v1; also your working copy) |
| `1_keycard-protected/` | Chapter 2 |
| `2_vault-datastore/` | Chapter 4 |
| `3_llm-masking/` | Chapter 5 |
| `4_linear-oauth/` | Chapters 6 and 7 |

Some chapters are missing from the table because they never touch the code: Chapter 1 happens in the Keycard console, Chapter 3 happens in your agent's config, and Chapter 7 is a zone policy (which is why `4_linear-oauth/` is current for both 6 and 7). You spend the workshop evolving your own copy; these folders are a safety net, not a place to edit.

To pick up from a checkpoint (here: stuck mid-Chapter 4, jumping to its finished state):

```sh
cd 2_vault-datastore       # the folder for the chapter you're stuck in
cp ../0_mcp-server/.env .  # bring your environment values along
npm install
npm run dev
```

The server comes up on the same port, so your agent connection carries over.

One special case: `0_mcp-server/` is both checkpoint 0 and the copy you've been editing, so there's no pristine sibling to jump into. To reset it to its original state instead:

```sh
git checkout -- 0_mcp-server
```

That restores the tracked files; your `.env` and `node_modules` are untracked and survive.

Grab an instructor if you'd rather get your own code unstuck. That's often the faster fix, and the bug is usually the lesson.
