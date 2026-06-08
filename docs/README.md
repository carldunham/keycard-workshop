# Workshop docs

Attendee-facing instructions for the AIE:WF 2026 Keycard workshop. Built with
[Astro Starlight](https://starlight.astro.build), themed to match
[docs.keycard.ai](https://docs.keycard.ai) (Iris accent, Geist, Lanyard slate).

## Develop

```sh
npm install
npm run dev      # http://localhost:4321
```

## Build

```sh
npm run build    # static output in ./dist
npm run preview  # serve the build locally
```

## Structure

- `src/content/docs/index.mdx`: landing (splash) page.
- `src/content/docs/chapters/`: the workshop chapters (currently outline stubs).
- `src/content/docs/reference/`: break-glass checkpoints, troubleshooting.
- `src/components/`: `AgentPrompt` (copyable agent prompt) and `Checkpoint`
  (the gate at the end of each chapter). Import these in any chapter `.mdx`.
- `src/styles/theme.css`: brand tokens mapped onto Starlight variables.
- `astro.config.mjs`: title, logo, sidebar (the chapter spine).

## TODOs before launch

- Confirm the repo URL and `site` deploy URL in `astro.config.mjs`.
- Fill in chapter bodies after the PoC build (they're outline stubs today).
- Finalize break-glass branch names in `reference/checkpoints.md`.

## Deploy

Static output deploys anywhere. On Vercel: framework preset **Astro**, root
directory `docs`, no extra config.
