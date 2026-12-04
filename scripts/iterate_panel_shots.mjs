#!/usr/bin/env node
// Fixture-only screenshot pipeline for the integrated NetSight ComputerPanel.
//
// Renders the PRODUCTION web build (web/dist, served by `vite preview` on
// 127.0.0.1:4173 by default) in headless Chromium and captures the panel at
// the narrow/desktop widths used by the T23/T24/T31 acceptance contracts.
//
// All data is synthetic: the paired session is seeded in sessionStorage and
// /api/v1/host is fulfilled by in-script fixtures with fictional names
// ("Fixture Office PC", pc.example). No real account, device, IP or telemetry
// is rendered. The output PNGs land in docs/iterate/shots/ and are safe to
// commit as test-fixture renders (they are not real-headset captures; those
// remain owned by zone F / T33).
//
// Usage:
//   cd web && npm run build && npm run preview &   # serves dist on :4173
//   node scripts/iterate_panel_shots.mjs
//   SHOT_BASE=http://127.0.0.1:4173 CHROME_EXE=/path/to/Chrome node scripts/iterate_panel_shots.mjs

import { chromium } from '../web/node_modules/playwright-core/index.mjs'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(SCRIPT_DIR, '..')
const OUT = path.join(ROOT, 'docs', 'iterate', 'shots')
const BASE = process.env.SHOT_BASE || 'http://127.0.0.1:4173/'

fs.mkdirSync(OUT, { recursive: true })

function findChromium() {
  if (process.env.CHROME_EXE && fs.existsSync(process.env.CHROME_EXE)) {
    return process.env.CHROME_EXE
  }
  const cacheRoot = path.join(process.env.HOME || '/tmp', 'Library', 'Caches', 'ms-playwright')
  if (fs.existsSync(cacheRoot)) {
    const versions = fs.readdirSync(cacheRoot)
      .filter((name) => name.startsWith('chromium-'))
      .sort()
      .reverse()
    for (const version of versions) {
      const candidate = path.join(
        cacheRoot, version, 'chrome-mac-arm64',
        'Google Chrome for Testing.app', 'Contents', 'MacOS', 'Google Chrome for Testing',
      )
      if (fs.existsSync(candidate)) return candidate
    }
  }
  return undefined // let playwright-core use its default browser resolution
}

const CHROME_EXE = findChromium()

// Rotating fictional samples so the recent-samples table accumulates rows.
const FIXTURE_SAMPLES = [
  { cpu: 7.4, ram: 59.4, used: 18.9, total: 31.8, gpu: 12.0 },
  { cpu: 4.8, ram: 59.4, used: 18.9, total: 31.8, gpu: 9.5 },
  { cpu: 4.6, ram: 61.2, used: 19.6, total: 31.8, gpu: 11.2 },
  { cpu: 23.4, ram: 61.2, used: 19.6, total: 31.8, gpu: 12.0 },
  { cpu: 12.1, ram: 60.1, used: 19.1, total: 31.8, gpu: 8.0 },
]

function hostPayload(i) {
  const s = FIXTURE_SAMPLES[i % FIXTURE_SAMPLES.length]
  return JSON.stringify({
    host: {
      hostname: 'Fixture Office PC',
      model: 'Fixture Laptop 14',
      os: 'windows/amd64',
      cpu_percent: s.cpu,
      ram_percent: s.ram,
      ram_used_gb: s.used,
      ram_total_gb: s.total,
      gpu_percent: s.gpu,
      gpu_available: true,
    },
  })
}

const SCOPE_BODY = JSON.stringify({
  ok: false,
  error: 'insufficient_scope',
  message: 'session lacks required scope: host:read',
  required_scope: 'host:read',
  session_scopes: ['telemetry:read'],
})

const browser = await chromium.launch({ executablePath: CHROME_EXE, headless: true })
const summary = []

async function shot(name, width, height, setup) {
  const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: 2 })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  // setup may be a before-load function or an object { setup, afterLoad }.
  const beforeFn = typeof setup === 'function' ? setup : setup?.setup
  const afterFn = typeof setup === 'function' ? undefined : setup?.afterLoad
  try {
    if (beforeFn) await beforeFn(page, context)
    await page.goto(BASE, { waitUntil: 'networkidle' })
    await page.waitForTimeout(600)
    if (afterFn) await afterFn(page)
    await page.waitForTimeout(400)
    const file = path.join(OUT, `${name}.png`)
    await page.screenshot({ path: file, fullPage: true })
    summary.push({ name, file: path.relative(ROOT, file).split(path.sep).join('/'), pageerrors: errors.length })
    console.log(`shot ${name}.png (${width}x${height}) pageerrors=${errors.length ? errors.slice(0, 2).join(' | ') : 'none'}`)
  } catch (err) {
    summary.push({ name, error: String(err) })
    console.error(`SHOT FAILED ${name}:`, err)
  } finally {
    await context.close()
  }
}

// Seed a paired host-only session (same origin as the preview server).
function seededSession(locale = 'zh-CN') {
  return async (page) => {
    await page.addInitScript(({ locale }) => {
      sessionStorage.setItem('netsight_host_session_v2', JSON.stringify({
        baseUrl: window.location.origin,
        token: 'fixture-session',
        scopes: ['host:read'],
      }))
      localStorage.setItem('netsight_locale', locale)
    }, { locale })
  }
}

function mockHost(page, mode = 'live') {
  let calls = 0
  return page.route('**/api/v1/host', async (route) => {
    if (mode === 'abort') return route.abort()
    if (mode === 'scope') {
      return route.fulfill({ status: 403, contentType: 'application/json', body: SCOPE_BODY })
    }
    const i = calls++
    return route.fulfill({ status: 200, contentType: 'application/json', body: hostPayload(i) })
  })
}

// ---- Unpaired pairing flow (static, no bridge needed) ----
await shot('panel-pair-zh-360', 360, 820)
await shot('panel-pair-zh-940', 940, 780)
await shot('panel-pair-en-940', 940, 780, {
  afterLoad: async (page) => {
    await page.getByRole('button', { name: 'English' }).click()
    await page.waitForTimeout(150)
  },
})
await shot('panel-hints-invalid-zh-320', 320, 880, {
  afterLoad: async (page) => {
    await page.getByRole('button', { name: '使用配对码' }).click()
    await page.getByLabel('伴侣地址').fill('http://untrusted.example')
    await page.getByLabel('六位配对码').fill('123')
    await page.waitForTimeout(150)
  },
})
await shot('panel-hints-valid-zh-940', 940, 800, {
  afterLoad: async (page) => {
    await page.getByRole('button', { name: '使用配对码' }).click()
    await page.getByLabel('伴侣地址').fill('pc.example:9477')
    await page.getByLabel('六位配对码').fill('123456')
    await page.waitForTimeout(150)
  },
})
await shot('panel-hints-en-360', 360, 940, {
  afterLoad: async (page) => {
    await page.getByRole('button', { name: 'English' }).click()
    await page.getByRole('button', { name: 'Use a pairing code' }).click()
    await page.getByLabel('Companion address').fill('http://untrusted.example')
    await page.getByLabel('Six-digit code').fill('12')
    await page.waitForTimeout(150)
  },
})
await shot('panel-help-zh-360', 360, 1040, {
  afterLoad: async (page) => {
    await page.getByRole('button', { name: '如何连接' }).click()
    await page.waitForTimeout(200)
  },
})

// ---- Paired home with synthetic live readings ----
await shot('panel-home-zh-940', 940, 860, async (page) => {
  await seededSession('zh-CN')(page)
  await mockHost(page, 'live')
})
await shot('panel-home-zh-360', 360, 940, async (page) => {
  await seededSession('zh-CN')(page)
  await mockHost(page, 'live')
})
await shot('panel-home-en-940', 940, 860, async (page) => {
  await seededSession('en-US')(page)
  await mockHost(page, 'live')
})

// ---- Recent samples history (wait for a few 5s polls to accumulate rows) ----
await shot('panel-history-zh-940', 940, 980, {
  setup: async (page) => {
    await seededSession('zh-CN')(page)
    await mockHost(page, 'live')
  },
  afterLoad: async (page) => {
    await page.waitForSelector('h1:has-text("Fixture Office PC")', { timeout: 10000 })
    await page.waitForTimeout(11500) // initial + two 5s polls -> several rows
    await page.getByRole('button', { name: '最近采样' }).click()
    await page.waitForTimeout(400)
  },
})
await shot('panel-history-zh-360', 360, 1000, {
  setup: async (page) => {
    await seededSession('zh-CN')(page)
    await mockHost(page, 'live')
  },
  afterLoad: async (page) => {
    await page.waitForSelector('h1:has-text("Fixture Office PC")', { timeout: 10000 })
    await page.waitForTimeout(11500)
    await page.getByRole('button', { name: '最近采样' }).click()
    await page.waitForTimeout(400)
  },
})

// ---- Settings with masked companion address ----
await shot('panel-settings-zh-940', 940, 900, {
  setup: async (page) => {
    await seededSession('zh-CN')(page)
    await mockHost(page, 'live')
  },
  afterLoad: async (page) => {
    await page.waitForSelector('h1:has-text("Fixture Office PC")', { timeout: 10000 })
    await page.getByRole('button', { name: '设置' }).first().click()
    await page.waitForTimeout(300)
  },
})

// ---- Offline alert card (connection aborted) ----
await shot('panel-offline-zh-940', 940, 820, async (page) => {
  await seededSession('zh-CN')(page)
  await mockHost(page, 'abort')
})

// ---- 403 insufficient_scope version/permission mismatch card ----
await shot('panel-scope-mismatch-zh-940', 940, 860, async (page) => {
  await seededSession('zh-CN')(page)
  await mockHost(page, 'scope')
})

await browser.close()

const failed = summary.filter((s) => s.error || s.pageerrors > 0)
const manifest = {
  generatedAt: new Date().toISOString(),
  base: BASE,
  fixtureOnly: true,
  shots: summary,
}
fs.writeFileSync(path.join(OUT, 'shot-manifest.json'), JSON.stringify(manifest, null, 2) + '\n')
console.log(`iterate panel shots done -> ${OUT} (${summary.length} captures, ${failed.length} with errors)`)
if (failed.length) {
  console.error('Some shots had page errors or failed:', JSON.stringify(failed, null, 2))
  process.exit(1)
}
