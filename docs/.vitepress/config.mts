import { defineConfig } from 'vitepress'
import { withMermaid } from 'vitepress-plugin-mermaid'
import { tabsMarkdownPlugin } from 'vitepress-plugin-tabs'
import { configureDiagramsPlugin } from 'vitepress-plugin-diagrams'
import llmstxt, { copyOrDownloadAsMarkdownButtons } from 'vitepress-plugin-llms'
import { plantumlMarkdownPlugin, plantumlVitePlugin } from 'vitepress-plugin-plantuml'
import { videoMarkdownPlugin } from 'vitepress-plugin-video'
import { pdfMarkdownPlugin } from 'vitepress-plugin-pdf'
import { qrcodeMarkdownPlugin } from 'vitepress-plugin-qrcode'
import { stepsMarkdownPlugin } from 'vitepress-plugin-steps'
import { collapseMarkdownPlugin } from 'vitepress-plugin-collapse'
import { markdownPlugin as markMarkdownPlugin } from 'vitepress-plugin-mark'
import { copyReadme } from './plugins/copy-readme'

// Must run before defineConfig() below: VitePress globs docs/ for its page
// list as soon as this config module finishes evaluating, so docs/readme.md
// has to exist by then, not later via a Vite buildStart hook.
copyReadme()

// https://vitepress.dev/reference/site-config
export default withMermaid(defineConfig({
  title: 'myCart',
  description: 'Open source shopping-cart backend API - a single-binary e-commerce solution',
  base: '/mycart/',

  // Ignore dead links for external directories added by GitHub workflow
  ignoreDeadLinks: [
    /^\/swagger\//,
    /^\/e2e\//,
    /http:\/\/localhost/,
    /\.\.\/k8s\//
  ],

  head: [
    ['link', { rel: 'icon', href: '/mycart/favicon.ico' }]
  ],

  // Internationalization
  locales: {
    root: {
      label: 'English',
      lang: 'en',
      themeConfig: {
        nav: [
          { text: 'Docs', link: '/' },
          { text: 'API', link: '/swagger/', target: '_blank', rel: 'noopener noreferrer' },
          { text: 'E2E', link: '/e2e/', target: '_blank', rel: 'noopener noreferrer' },
          { text: 'GitHub', link: 'https://github.com/shurco/mycart' }
        ],
        sidebar: [
          {
            text: 'Guide',
            items: [
              { text: 'Introduction', link: '/' },
              { text: 'Getting Started', link: '/readme' },
              { text: 'Customization', link: '/customization' },
              { text: 'Payment Customization', link: '/payment-customization' },
              { text: 'Using PostgreSQL', link: '/using-postgresql' },
              { text: 'Web application firewall', link: '/waf' },
              { text: 'Migration from LiteCart', link: '/migration-from-litecart' },
              { text: 'Development on BSD', link: '/development-on-bsd' }
            ]
          }
        ],
        editLink: {
          pattern: 'https://github.com/shurco/mycart/edit/main/docs/:path',
          text: 'Edit this page on GitHub'
        },
        footer: {
          message: 'Released under the MIT License.',
          copyright: 'Copyright © 2024-present shurco'
        }
      }
    },
    ko: {
      label: '한국어',
      lang: 'ko',
      link: '/ko/',
      themeConfig: {
        nav: [
          { text: '문서', link: '/ko/' },
          { text: 'API', link: '/swagger/', target: '_blank', rel: 'noopener noreferrer' },
          { text: 'E2E', link: '/e2e/', target: '_blank', rel: 'noopener noreferrer' },
          { text: 'GitHub', link: 'https://github.com/shurco/mycart' }
        ],
        sidebar: [
          {
            text: '가이드',
            items: [
              { text: '소개', link: '/ko/' },
              { text: '시작하기', link: '/ko/readme' },
              { text: '커스터마이제이션', link: '/ko/customization' },
              { text: '결제 커스터마이제이션', link: '/ko/payment-customization' },
              { text: 'LiteCart에서 마이그레이션', link: '/ko/migration-from-litecart' },
              { text: 'BSD 개발', link: '/ko/development-on-bsd' }
            ]
          }
        ],
        editLink: {
          pattern: 'https://github.com/shurco/mycart/edit/main/docs/:path',
          text: 'GitHub에서 이 페이지 편집'
        },
        footer: {
          message: 'MIT 라이선스로 배포됩니다.',
          copyright: 'Copyright © 2024-present shurco'
        }
      }
    }
  },

  // Vite plugins configuration
  vite: {
    plugins: [llmstxt(), plantumlVitePlugin()],
    ssr: {
      // The vitepress-plugin-* client packages (and their shared
      // vitepress-plugin-toolkit dependency) rely on Vite-only globals
      // (import.meta.env) and import "vitepress/client" in their SSR
      // entries. VitePress's own ssr.noExternal only covers the
      // "vitepress" package itself, so left externalized these packages
      // run as raw, unbundled Node modules during SSR and fail. Bundling
      // the whole family here avoids that.
      noExternal: [/^vitepress-plugin-/]
    }
  },

  // Markdown plugins configuration
  markdown: {
    config(md) {
      md.use(tabsMarkdownPlugin)
      md.use(configureDiagramsPlugin, {
        krokilUrl: 'https://kroki.io'
      })
      md.use(copyOrDownloadAsMarkdownButtons)
      md.use(plantumlMarkdownPlugin)
      md.use(videoMarkdownPlugin, {
        artplayer: true,
        youtube: true,
        bilibili: true,
        acfun: true
      })
      md.use(pdfMarkdownPlugin)
      md.use(qrcodeMarkdownPlugin)
      md.use(stepsMarkdownPlugin)
      md.use(collapseMarkdownPlugin)
      md.use(markMarkdownPlugin)
    },
    languageAlias: { plantuml: 'txt' }
  },

  // Mermaid configuration
  mermaid: {
    theme: 'default'
  },

  // Shared theme config (applies to all locales)
  themeConfig: {
    socialLinks: [
      { icon: 'github', link: 'https://github.com/shurco/mycart' }
    ],
    search: {
      provider: 'local'
    }
  }
}))
