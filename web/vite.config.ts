import react from '@vitejs/plugin-react'
import type { Plugin } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'
import { defineConfig } from 'vitest/config'

function csp(isDemo: boolean): Plugin {
  const connectSrc = isDemo
    ? "'self'"
    : "'self' https://identitytoolkit.googleapis.com https://securetoken.googleapis.com"
  const policy = [
    "default-src 'self'",
    `connect-src ${connectSrc}`,
    "img-src 'self' data: blob:",
    "style-src 'self' 'unsafe-inline'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'none'",
  ].join('; ')
  return {
    name: 'moku-csp',
    apply: 'build',
    transformIndexHtml: () => [
      {
        tag: 'meta',
        attrs: { 'http-equiv': 'Content-Security-Policy', content: policy },
        injectTo: 'head-prepend',
      },
    ],
  }
}

function demoMeta(): Plugin {
  return {
    name: 'moku-demo-meta',
    transformIndexHtml: (html) => ({
      html: html.replace('<title>moku</title>', '<title>moku (prototype)</title>'),
      tags: [{ tag: 'meta', attrs: { name: 'robots', content: 'noindex, nofollow' }, injectTo: 'head' }],
    }),
  }
}

export default defineConfig(({ mode }) => {
  const isDemo = mode === 'demo'
  return {
    base: isDemo ? './' : '/',
    plugins: [
      react(),
      csp(isDemo),
      isDemo && demoMeta(),
      VitePWA({
        strategies: 'injectManifest',
        srcDir: 'src',
        filename: 'sw.ts',
        registerType: 'autoUpdate',
        manifest: {
          name: isDemo ? 'moku (prototype)' : 'moku',
          short_name: 'moku',
          description: 'Calm personal morning weather and news brief',
          lang: 'zh-Hant-TW',
          start_url: isDemo ? './' : '/',
          display: 'standalone',
          orientation: 'portrait',
          theme_color: '#a9dfff',
          background_color: '#ffffff',
          icons: [
            { src: 'icon-180.png', sizes: '180x180', type: 'image/png' },
            { src: 'icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
            { src: 'icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
            { src: 'icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
          ],
        },
        injectManifest: {
          globPatterns: ['**/*.{js,css,html,svg,png,webmanifest,woff2}'],
        },
      }),
    ],
    server: {
      proxy: {
        '/api': 'http://127.0.0.1:8787',
        '/health': 'http://127.0.0.1:8787',
      },
    },
    test: {
      environment: 'jsdom',
      include: ['src/**/*.test.{ts,tsx}'],
    },
  }
})
