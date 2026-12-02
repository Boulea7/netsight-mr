export type SfxCue = 'lock' | 'deck_open' | 'execute' | 'confirm_complete' | 'error'

/**
 * Opt-in Web Audio API synthetic tactical SFX.
 * Strictly SILENT during hover/gaze sweep (anti-Midas-touch ergonomics).
 * Only fires on deliberate lock commit, deck open, action execute, or confirm completion.
 */
class TacticalSfxEngine {
  private enabled = false
  private ctx: AudioContext | null = null

  public isEnabled(): boolean {
    return this.enabled
  }

  public setEnabled(next: boolean): void {
    this.enabled = next
    if (next) {
      this.ensureContext()
    }
  }

  private ensureContext(): AudioContext | null {
    if (typeof window === 'undefined') return null
    const AudioCtx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
    if (!AudioCtx) return null
    if (!this.ctx) {
      try {
        this.ctx = new AudioCtx()
      } catch {
        return null
      }
    }
    if (this.ctx.state === 'suspended') {
      void this.ctx.resume().catch(() => {})
    }
    return this.ctx
  }

  public play(cue: SfxCue): void {
    if (!this.enabled) return
    const ctx = this.ensureContext()
    if (!ctx) return

    const now = ctx.currentTime
    switch (cue) {
      case 'lock': {
        this.tone(ctx, 540, 810, now, 0.085, 0.055, 'triangle')
        this.tone(ctx, 1080, 1080, now + 0.07, 0.05, 0.03, 'sine')
        break
      }
      case 'deck_open': {
        this.tone(ctx, 420, 640, now, 0.09, 0.04, 'sine')
        break
      }
      case 'execute': {
        this.tone(ctx, 680, 960, now, 0.06, 0.05, 'triangle')
        this.tone(ctx, 960, 1280, now + 0.055, 0.09, 0.045, 'sine')
        break
      }
      case 'confirm_complete': {
        this.tone(ctx, 320, 480, now, 0.08, 0.055, 'sawtooth')
        this.tone(ctx, 640, 1120, now + 0.08, 0.14, 0.05, 'triangle')
        break
      }
      case 'error': {
        this.tone(ctx, 220, 165, now, 0.13, 0.055, 'sawtooth')
        break
      }
    }
  }

  private tone(
    ctx: AudioContext,
    startHz: number,
    endHz: number,
    startTime: number,
    durationSec: number,
    peakGain: number,
    type: OscillatorType,
  ): void {
    try {
      const osc = ctx.createOscillator()
      const gain = ctx.createGain()
      osc.type = type
      osc.frequency.setValueAtTime(startHz, startTime)
      osc.frequency.exponentialRampToValueAtTime(Math.max(40, endHz), startTime + durationSec)

      gain.gain.setValueAtTime(0.0001, startTime)
      gain.gain.linearRampToValueAtTime(peakGain, startTime + 0.012)
      gain.gain.exponentialRampToValueAtTime(0.0001, startTime + durationSec)

      osc.connect(gain)
      gain.connect(ctx.destination)
      osc.start(startTime)
      osc.stop(startTime + durationSec + 0.01)
    } catch {
      // Ignore Web Audio errors in headless environments
    }
  }
}

export const tacticalSfx = new TacticalSfxEngine()
