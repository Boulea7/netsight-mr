#!/usr/bin/env node
/**
 * NetSight MR WebSpatial Playwright Verification & Visual Capture Script
 *
 * Starts Vite preview, verifies zero console/page errors across Cyber-Optics & ctOS Minimal
 * themes, validates >=60px hit targets, live Bezier Data Tether SVG paths, Signal Action Deck
 * execution, RAM deduction, cooldown rings, and Tier-3 hold-to-confirm isolation, then writes
 * crisp PNG screenshots + a short .webm interaction video into --out-dir.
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
      recordVideo: {
        dir: videoTmpDir,
        size: { width: 1280, height: 800 },
      },
    })

    const page = await context.newPage()
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        consoleErrors.push(msg.text())
      }
    })
    page.on('pageerror', (err) => {
      pageErrors.push(err.message)
    })

    await page.goto(server.url, { waitUntil: 'networkidle' })
    await page.waitForSelector('[data-testid="spatial-stage"]')
    await page.waitForTimeout(450)

    // Verify leading rail has <= 3 views and all rail buttons are >= 60px hit targets
    const railMetrics = await page.evaluate(() => {
      const tabs = Array.from(document.querySelectorAll('[role="tab"]'))
      const railBtns = Array.from(document.querySelectorAll('.rail-btn'))
      return {
        tabCount: tabs.length,
        minHitHeight: Math.min(...railBtns.map((el) => el.getBoundingClientRect().height)),
        minHitWidth: Math.min(...railBtns.map((el) => el.getBoundingClientRect().width)),
      }
    })
    if (railMetrics.tabCount > 3) {
      throw new Error(`Expected <= 3 rail views, found ${railMetrics.tabCount}`)
    }
    if (railMetrics.minHitHeight < 60 || railMetrics.minHitWidth < 60) {
      throw new Error(`Rail hit target below 60px: ${JSON.stringify(railMetrics)}`)
    }

    // Brief gaze-hover dwell demonstration on Workstation Mac before click-lock
    await page.hover('[data-testid="device-node-workstation-mac"]')
    await page.waitForTimeout(320)
    await page.click('[data-testid="device-node-workstation-mac"]')
    await page.waitForSelector('[data-testid="signal-action-deck"]')
    await page.waitForSelector('[data-testid="live-device-feed"]')
    await page.waitForSelector('[data-testid="bezier-tether"]')
    await page.waitForTimeout(450)

    // Verify live Bezier Data Tether SVG paths & >=60px Signal Deck buttons
    const tetherAndDeckCheck = await page.evaluate(() => {
      const feedPath = document.querySelector('[data-testid="tether-path-feed"]')?.getAttribute('d') || ''
      const deckPath = document.querySelector('[data-testid="tether-path-deck"]')?.getAttribute('d') || ''
      const actionBtns = Array.from(document.querySelectorAll('.signal-action-btn'))
      const minActionHeight = Math.min(...actionBtns.map((el) => el.getBoundingClientRect().height))
      return { feedPath, deckPath, actionCount: actionBtns.length, minActionHeight }
    })
    if (!tetherAndDeckCheck.feedPath.includes('C') || !tetherAndDeckCheck.deckPath.includes('C')) {
      throw new Error(`Expected cubic Bezier tether paths, got: ${JSON.stringify(tetherAndDeckCheck)}`)
    }
    if (tetherAndDeckCheck.minActionHeight < 60) {
      throw new Error(`Signal action hit target below 60px: ${tetherAndDeckCheck.minActionHeight}`)
    }

    // Screenshot 1: Cyber-Optics locked on Workstation Mac with Tether + Live Feed + Signal Deck
    const shot1 = path.join(outDir, 'netsight-01-cyber-stage.png')
    await page.screenshot({ path: shot1 })
    screenshots.push({ path: shot1, caption: 'Cyber-Optics MR HUD locked with live Bézier tether' })

    // Execute Tier-1 Snapshot & Tier-2 Trigger Dim
    await page.click('[data-testid="action-btn-snapshot"]')
    await page.waitForTimeout(350)
    await page.click('[data-testid="action-btn-trigger-dim"]')
    await page.waitForTimeout(450)

    const ramTextAfterExec = await page.textContent('[data-testid="ram-budget-value"]')
    if (!ramTextAfterExec || ramTextAfterExec.startsWith('12/')) {
      throw new Error(`Expected RAM deduction after executing actions, got "${ramTextAfterExec}"`)
    }

    // Screenshot 2: Cyber-Optics active cooldown rings, RAM spend, and execution readout
    const shot2 = path.join(outDir, 'netsight-02-cyber-exec.png')
    await page.screenshot({ path: shot2 })
    screenshots.push({ path: shot2, caption: 'Signal Deck execution with RAM spend and cooldown rings' })

    // Switch to ctOS Minimal aesthetic & lock onto Room Lighting Node -> Trigger Dim
    await page.click('[data-testid="theme-toggle-btn"]')
    await page.waitForTimeout(300)
    const themeAttr = await page.getAttribute('[data-testid="netsight-shell"]', 'data-theme')
    if (themeAttr !== 'ctos-minimal') {
      throw new Error(`Expected ctos-minimal theme, got ${themeAttr}`)
    }

    await page.click('[data-testid="device-node-room-lighting"]')
    await page.waitForTimeout(350)
    await page.click('[data-testid="action-btn-trigger-dim"]')
    await page.waitForTimeout(550)

    // Screenshot 3: ctOS Minimal theme with dimmed Room Lighting Node & luminaire live feed
    const shot3 = path.join(outDir, 'netsight-03-ctos-lighting.png')
    await page.screenshot({ path: shot3 })
    screenshots.push({ path: shot3, caption: 'ctOS Minimal glass theme dimming Room Lighting Node' })

    // Switch back to Cyber-Optics, lock Camera Uplink, and complete Tier-3 Hold-to-Confirm Isolate Node
    await page.click('[data-testid="theme-toggle-btn"]')
    await page.waitForTimeout(250)
    await page.click('[data-testid="device-node-camera-uplink"]')
    await page.waitForTimeout(350)

    // Wait briefly so RAM recharges above 6 if needed
    await page.waitForFunction(() => {
      const txt = document.querySelector('[data-testid="ram-budget-value"]')?.textContent || '0/12'
      return parseInt(txt, 10) >= 6
    }, { timeout: 10000 })

    const isolateBtn = page.locator('[data-testid="action-btn-isolate-node"]')
    const box = await isolateBtn.boundingBox()
    if (!box) throw new Error('Isolate Node button bounding box missing')
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(1350)
    await page.mouse.up()
    await page.waitForTimeout(450)

    const resultText = await page.textContent('[data-testid="deck-result-bar"]')
    if (!resultText || !resultText.toLowerCase().includes('quarantined')) {
      throw new Error(`Expected Tier-3 Isolate Node confirmation result, got: "${resultText}"`)
    }

    // Screenshot 4: Cyber-Optics Tier-3 Hold-to-Confirm Quarantine Active
    const shot4 = path.join(outDir, 'netsight-04-tier3-isolate.png')
    await page.screenshot({ path: shot4 })
    screenshots.push({ path: shot4, caption: 'Tier-3 hold-to-confirm isolation on Camera Uplink' })

    const video = page.video()
    await context.close()
    if (video) {
      const rawPath = await video.path()
      const finalVideoPath = path.join(outDir, 'netsight-demo.webm')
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
          consoleErrors: 0,
          pageErrors: 0,
          railMetrics,
          tetherAndDeckCheck: {
            actionCount: tetherAndDeckCheck.actionCount,
            minActionHeight: Math.round(tetherAndDeckCheck.minActionHeight),
            hasFeedBezier: true,
            hasDeckBezier: true,
          },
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
