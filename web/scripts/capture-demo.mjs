#!/usr/bin/env node
/**
 * NetSight MR WebSpatial Playwright Verification & Visual Capture Script (v2 Truthful UI)
 *
 * Starts Vite preview, verifies zero console/page errors across Cyber-Optics & ctOS Minimal
 * themes and zh-CN / en-US locales, validates <= 3 rail views and >= 60px hit targets,
 * captures the truthful unpaired Kiroshi onboarding stage, 4-stage onboarding wizard,
 * and (when a live bridge is running at --bridge-url or 127.0.0.1:9477) real paired devices.
 */

import { spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const WEB_DIR = path.resolve(__dirname, '..')

function parseArgs(argv) {
  let outDir = process.env.CAPTURE_OUT_DIR || path.join(WEB_DIR, '.capture-out')
  let port = Number(process.env.CAPTURE_PORT || 4179)
  let baseUrl = process.env.CAPTURE_BASE_URL || ''

  for (let i = 2; i < argv.length; i++) {
    const arg = argv[i]
    if (arg === '--out-dir' && argv[i + 1]) {
      outDir = path.resolve(argv[++i])
    } else if (arg === '--port' && argv[i + 1]) {
      port = Number(argv[++i])
    } else if (arg === '--url' && argv[i + 1]) {
      baseUrl = argv[++i]
    }
  }
  return { outDir, port, baseUrl }
}

function findChromiumExecutable() {
  if (process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH) {
    return process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH
  }
  try {
    const defaultPath = chromium.executablePath()
    if (defaultPath && fs.existsSync(defaultPath)) {
      return defaultPath
    }
  } catch {
    // Fall through to cached browser discovery
  }

  const cacheRoots = [
    path.join(os.homedir(), 'Library', 'Caches', 'ms-playwright'),
    path.join(os.homedir(), '.cache', 'ms-playwright'),
  ]
  for (const root of cacheRoots) {
    if (!fs.existsSync(root)) continue
    const entries = fs
      .readdirSync(root)
      .filter((name) => name.startsWith('chromium-'))
      .sort()
      .reverse()
    for (const entry of entries) {
      const candidates = [
        path.join(root, entry, 'chrome-mac-arm64', 'Google Chrome for Testing.app', 'Contents', 'MacOS', 'Google Chrome for Testing'),
        path.join(root, entry, 'chrome-mac', 'Chromium.app', 'Contents', 'MacOS', 'Chromium'),
        path.join(root, entry, 'chrome-linux', 'chrome'),
      ]
      for (const candidate of candidates) {
        if (fs.existsSync(candidate)) {
          return candidate
        }
      }
    }
  }
  return undefined
}

async function waitForHttp(url, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url)
      if (res.ok) return
    } catch {
      // Server still booting
    }
    await new Promise((r) => setTimeout(r, 200))
  }
  throw new Error(`Timed out waiting for preview server at ${url}`)
}

async function startPreviewServer(port) {
  const distIndex = path.join(WEB_DIR, 'dist', 'index.html')
  if (!fs.existsSync(distIndex)) {
    throw new Error('dist/index.html missing — run `npm run build` before capture-demo.mjs')
  }

  const proc = spawn(
    process.execPath,
    [path.join(WEB_DIR, 'node_modules', 'vite', 'bin', 'vite.js'), 'preview', '--host', '127.0.0.1', '--port', String(port), '--strictPort'],
    {
      cwd: WEB_DIR,
      stdio: ['ignore', 'pipe', 'pipe'],
    },
  )

  let stderr = ''
  proc.stderr.on('data', (chunk) => {
    stderr += chunk.toString()
  })

  const url = `http://127.0.0.1:${port}/`
  try {
    await waitForHttp(url, 12000)
  } catch (err) {
    proc.kill('SIGTERM')
    throw new Error(`${err.message}\nPreview stderr:\n${stderr}`)
  }

  return {
    url,
    stop: async () => {
      if (!proc.killed) {
        proc.kill('SIGTERM')
        await new Promise((resolve) => {
          const timer = setTimeout(resolve, 1500)
          proc.once('exit', () => {
            clearTimeout(timer)
            resolve()
          })
        })
      }
    },
  }
}

async function main() {
  const { outDir, port, baseUrl } = parseArgs(process.argv)
  fs.mkdirSync(outDir, { recursive: true })
  const videoTmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'netsight-video-'))

  const server = baseUrl ? { url: baseUrl, stop: async () => {} } : await startPreviewServer(port)
  const executablePath = findChromiumExecutable()

  const consoleErrors = []
  const pageErrors = []
  const screenshots = []

  let browser
  let recordedVideoPath = null

  try {
    browser = await chromium.launch({
      headless: true,
      executablePath,
    })

    const context = await browser.newContext({
      viewport: { width: 1280, height: 800 },
      deviceScaleFactor: 2,
      locale: 'zh-CN',
      recordVideo: {
        dir: videoTmpDir,
        size: { width: 1280, height: 800 },
      },
    })

    const page = await context.newPage()
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        const txt = msg.text()
        // Ignore expected connection refused log when local netdeck-bridge is not running
        if (!txt.includes('ERR_CONNECTION_REFUSED') && !txt.includes('127.0.0.1:9477')) {
          consoleErrors.push(txt)
        }
      }
    })
    page.on('pageerror', (err) => {
      pageErrors.push(err.message)
    })

    await page.goto(server.url, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="spatial-stage"]')
    await page.waitForTimeout(600)

    // Verify leading rail has <= 3 views and all rail buttons are >= 60px hit targets
    const railMetrics = await page.evaluate(() => {
      const tabs = Array.from(document.querySelectorAll('[role="tab"]'))
      const railBtns = Array.from(document.querySelectorAll('.rail-btn'))
      const canvasCount = document.querySelectorAll('canvas').length
      return {
        tabCount: tabs.length,
        minHitHeight: Math.min(...railBtns.map((el) => el.getBoundingClientRect().height)),
        minHitWidth: Math.min(...railBtns.map((el) => el.getBoundingClientRect().width)),
        canvasCount,
      }
    })
    if (railMetrics.tabCount > 3) {
      throw new Error(`Expected <= 3 rail views, found ${railMetrics.tabCount}`)
    }
    if (railMetrics.minHitHeight < 60 || railMetrics.minHitWidth < 60) {
      throw new Error(`Rail hit target below 60px: ${JSON.stringify(railMetrics)}`)
    }
    if (railMetrics.canvasCount > 0) {
      throw new Error(`Expected zero fake <canvas> elements, found ${railMetrics.canvasCount}`)
    }

    // Screenshot 1: Truthful Kiroshi Stage in default Simplified Chinese (zh-CN)
    const shot1 = path.join(outDir, 'netsight-01-kiroshi-stage-zh.png')
    await page.screenshot({ path: shot1 })
    screenshots.push({ path: shot1, caption: 'Kiroshi Optics truthful onboarding stage (zh-CN)' })

    // If a live local bridge is running and auto-pair is ready, pair with 1 tap!
    const autoPairBtn = page.locator('[data-testid="stage-auto-pair-btn"]')
    const liveBridgePaired = await autoPairBtn.isVisible().catch(() => false)
    if (liveBridgePaired) {
      await autoPairBtn.click()
      await page.waitForTimeout(800)
      const shotLive = path.join(outDir, 'netsight-02-live-bridge-stage.png')
      await page.screenshot({ path: shotLive })
      screenshots.push({ path: shotLive, caption: 'Live Mac Companion Bridge paired stage' })
    }

    // Open 4-Stage Guided Onboarding Wizard
    await page.click('[data-testid="rail-view-bridge"]')
    await page.waitForSelector('[data-testid="bridge-connect-view"]')
    await page.waitForTimeout(350)

    // Screenshot 2: Stage 0 Live LAN Radar
    const shot2 = path.join(outDir, 'netsight-02-wizard-stage0-radar.png')
    await page.screenshot({ path: shot2 })
    screenshots.push({ path: shot2, caption: 'Stage 0 Live LAN Radar onboarding view' })

    // Stage 1 Bridge Pair & Stage 2 Protocol Hubs
    await page.click('[data-testid="wizard-stage-1-btn"]')
    await page.waitForTimeout(300)
    const shot3 = path.join(outDir, 'netsight-03-wizard-stage1-pair.png')
    await page.screenshot({ path: shot3 })
    screenshots.push({ path: shot3, caption: 'Stage 1 Mac Companion Bridge auto-pair & LAN claim' })

    // Toggle to English (en-US) + ctOS Minimal theme
    await page.click('[data-testid="locale-toggle-btn"]')
    await page.click('[data-testid="theme-toggle-btn"]')
    await page.click('[data-testid="wizard-stage-2-btn"]')
    await page.waitForTimeout(350)

    const shellState = await page.evaluate(() => {
      const shell = document.querySelector('[data-testid="netsight-shell"]')
      return {
        theme: shell?.getAttribute('data-theme'),
        locale: shell?.getAttribute('data-locale'),
      }
    })
    if (shellState.theme !== 'ctos-minimal' || shellState.locale !== 'en-US') {
      throw new Error(`Expected ctos-minimal + en-US after toggles, got ${JSON.stringify(shellState)}`)
    }

    const shot4 = path.join(outDir, 'netsight-04-ctos-en-stage2-hubs.png')
    await page.screenshot({ path: shot4 })
    screenshots.push({ path: shot4, caption: 'ctOS Minimal theme + English Stage 2 Protocol Hubs' })

    const video = page.video()
    await context.close()
    if (video) {
      const rawPath = await video.path()
      const finalVideoPath = path.join(outDir, 'netsight-v2-capture.webm')
      fs.copyFileSync(rawPath, finalVideoPath)
      recordedVideoPath = finalVideoPath
    }

    if (consoleErrors.length > 0 || pageErrors.length > 0) {
      throw new Error(
        `Runtime errors detected:\nconsoleErrors=${JSON.stringify(consoleErrors)}\npageErrors=${JSON.stringify(pageErrors)}`,
      )
    }

    console.log(
      JSON.stringify(
        {
          ok: true,
          url: server.url,
          liveBridgePaired,
          consoleErrors: 0,
          pageErrors: 0,
          railMetrics,
          shellState,
          screenshots,
          video: recordedVideoPath,
        },
        null,
        2,
      ),
    )
  } finally {
    if (browser) await browser.close()
    await server.stop()
    try {
      for (const entry of fs.readdirSync(videoTmpDir)) {
        fs.unlinkSync(path.join(videoTmpDir, entry))
      }
      fs.rmdirSync(videoTmpDir)
    } catch {
      // Ignore temp cleanup failure
    }
  }
}

main().catch((err) => {
  console.error('[capture-demo] FAILED:', err)
  process.exit(1)
})
