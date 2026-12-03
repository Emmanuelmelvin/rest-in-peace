import { defineConfig } from 'vitepress'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { execSync } from 'node:child_process'

const repo = 'https://github.com/Emmanuelmelvin/rest-in-peace'

// The newest release tag reachable from what's being built, for the version
// menu in the nav. The docs workflow fetches tags and rebuilds when a release
// is published, so this follows releases without anyone editing it.
const latestRelease = (() => {
  try {
    return execSync('git describe --tags --abbrev=0 --match "v*"', { stdio: ['ignore', 'pipe', 'ignore'] })
      .toString()
      .trim()
  } catch {
    return '' // no tags yet, or not a git checkout
  }
})()

const releasesNav = latestRelease
  ? {
      text: latestRelease,
      items: [
        { text: 'Release notes', link: `${repo}/releases/tag/${latestRelease}` },
        { text: 'All releases', link: `${repo}/releases` },
        { text: 'Install or update', link: '/guide/install' }
      ]
    }
  : { text: 'Releases', link: `${repo}/releases` }

// Highlight ```basic blocks with the same TextMate grammar the VS Code
// extension ships, so the site and the editor colour code the same way.
const ripGrammar = JSON.parse(
  readFileSync(
    fileURLToPath(new URL('../../editors/vscode/syntaxes/ripbasic.tmLanguage.json', import.meta.url)),
    'utf8'
  )
)

// docs/ also holds the project's internal planning notes. They stay in the
// repository but are not part of the site.
const internal = ['phase*-tracks.md', 'bugbash.md', 'kiro.md', 'demo-video.md', 'README.md', 'node_modules/**']

// GitHub Pages serves a project site from /<repo>/. Override with DOCS_BASE
// for a custom domain (DOCS_BASE=/).
const base = process.env.DOCS_BASE ?? '/rest-in-peace/'

// Anchors the way GitHub makes them, so the in-page links written for
// GitHub (#1-source-files-and-modes) work on the site too.
const githubSlug = (s: string) =>
  s
    .trim()
    .toLowerCase()
    .replace(/<[^>]*>/g, '')
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .replace(/\s/g, '-')

export default defineConfig({
  base,
  title: 'RIP BASIC',
  titleTemplate: ':title · RIP BASIC',
  description: 'BASIC, raised from the grave for production backends. Compiles to one static Go binary.',
  lang: 'en-US',
  cleanUrls: true,
  lastUpdated: true,
  srcExclude: internal,
  // localhost links in the guides are where your own server runs.
  ignoreDeadLinks: 'localhostLinks',
  appearance: 'dark',

  head: [['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}favicon.svg` }]],

  markdown: {
    anchor: { slugify: githubSlug },
    languages: [{ ...ripGrammar, name: 'basic', aliases: ['bas', 'ripbasic'] }],
    theme: { light: 'github-light', dark: 'github-dark' },
    config(md) {
      // The reference pages are also read on GitHub, where they link to
      // repository files outside docs/ (../.kiro/..., ../rt). On the site
      // those point at the repository instead.
      const fallback = md.renderer.rules.link_open
      md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
        const href = tokens[idx].attrGet('href')
        if (href && href.startsWith('../')) {
          const path = href.replace(/^(\.\.\/)+/, '')
          tokens[idx].attrSet('href', `${repo}/blob/main/${path}`)
          tokens[idx].attrSet('target', '_blank')
          tokens[idx].attrSet('rel', 'noreferrer')
        }
        return fallback ? fallback(tokens, idx, options, env, self) : self.renderToken(tokens, idx, options)
      }
    }
  },

  themeConfig: {
    logo: { src: '/favicon.svg', alt: '' },
    siteTitle: 'RIP BASIC',

    nav: [
      { text: 'Guide', link: '/guide/install', activeMatch: '/guide/' },
      { text: 'Reference', link: '/language', activeMatch: '^/(language|grammar|reference/)' },
      { text: 'Examples', link: '/guide/examples' },
      { text: 'Benchmarks', link: '/benchmarks' },
      releasesNav
    ],

    sidebar: [
      {
        text: 'Getting started',
        items: [
          { text: 'Install', link: '/guide/install' },
          { text: 'Quick start', link: '/guide/quick-start' },
          { text: 'A tour of the language', link: '/guide/tour' },
          { text: 'Editor support', link: '/guide/editor' }
        ]
      },
      {
        text: 'Building',
        items: [
          { text: 'Examples', link: '/guide/examples' },
          { text: 'Shipping a binary', link: '/guide/deploy' },
          { text: 'The playground', link: '/guide/playground' },
          { text: 'Streaming and realtime', link: '/realtime' },
          { text: 'How it works', link: '/guide/how-it-works' }
        ]
      },
      {
        text: 'Reference',
        items: [
          { text: 'Language reference', link: '/language' },
          { text: 'Built-in functions', link: '/reference/builtins' },
          { text: 'Keywords and types', link: '/reference/keywords' },
          { text: 'CLI', link: '/language#13-cli' },
          { text: 'Grammar (EBNF)', link: '/grammar' }
        ]
      },
      {
        text: 'More',
        items: [
          { text: 'Benchmarks', link: '/benchmarks' },
          { text: 'Releases', link: `${repo}/releases` }
        ]
      }
    ],

    outline: { level: [2, 3] },
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repo }],
    editLink: {
      pattern: `${repo}/edit/main/docs/:path`,
      text: 'Edit this page on GitHub'
    },
    footer: {
      message: 'MIT licensed. Built for Kiroween 2026.',
      copyright: 'READY.'
    }
  }
})
