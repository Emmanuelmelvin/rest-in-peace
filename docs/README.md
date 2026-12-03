# docs/

This folder is both the Markdown docs you can read on GitHub and the source of the docs site, built with [VitePress](https://vitepress.dev).

## Run the site locally

```sh
cd docs
npm install
npm run dev      # http://localhost:5173/rest-in-peace/
npm run build    # static site in docs/.vitepress/dist
```

## What's where

| Path | |
|---|---|
| `index.md` | The site's home page |
| `guide/` | Install, quick start, tour, editor, examples, deploying, playground, how it works |
| `language.md`, `grammar.md`, `benchmarks.md` | The reference pages, served as they are |
| `reference/builtins.md`, `reference/keywords.md` | Generated before every `dev` and `build` from `editors/vscode/src/reference.json` by `.vitepress/gen-reference.mjs`. Gitignored: edit `reference.json` instead |
| `.vitepress/config.mts` | Navigation, sidebar, highlighting (the VS Code extension's grammar) and link handling |
| `.vitepress/theme/` | Colours and fonts |

`phase*-tracks.md`, `bugbash.md`, `kiro.md` and this file are project notes. They are excluded from the site in `config.mts` (`srcExclude`).

Links in the reference pages that point outside `docs/` (for example `../.kiro/...`) work on GitHub as they are, and are rewritten to GitHub URLs on the site.

## Publishing

`.github/workflows/docs.yml` builds the site on pull requests and deploys it to GitHub Pages from `main`. Pages must be set to **Source: GitHub Actions** in the repository settings. For a custom domain, build with `DOCS_BASE=/`.
