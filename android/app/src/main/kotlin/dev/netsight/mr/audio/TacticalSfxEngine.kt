package dev.netsight.mr.audio

import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioTrack
import dev.netsight.mr.model.OpticsSfxCue
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.math.PI
import kotlin.math.exp
import kotlin.math.sin

/**
 * Pure PCM16 waveform synthesizer for tactical sci-fi UI cues.
 * Strictly triggered ONLY on deliberate lock commits, deck open, confirm arming, and action execution.
 * Casual gaze hover / scanning emits ZERO cues (anti-Midas-touch guarantee).
 */
object TacticalWaveformSynth {
    const val SAMPLE_RATE_HZ = 44_100

    fun synthesize(cue: OpticsSfxCue): ShortArray = when (cue) {
        OpticsSfxCue.LOCK_COMMIT -> renderSweep(
            durationMs = 82,
            startHz = 540.0,
            endHz = 1120.0,
            harmonicRatio = 1.5,
            amplitude = 0.24,
        )

        OpticsSfxCue.DECK_OPEN -> renderChord(
            durationMs = 115,
            freqsHz = doubleArrayOf(587.33, 880.0, 1174.66),
            staggerMs = 18.0,
            amplitude = 0.20,
        )

        OpticsSfxCue.ACTION_EXECUTE -> renderDoublePulse(
            firstHz = 740.0,
            secondHz = 1480.0,
            pulseMs = 52,
            gapMs = 26,
            amplitude = 0.25,
        )

        OpticsSfxCue.CONFIRM_ARMED -> renderSweep(
            durationMs = 95,
            startHz = 360.0,
            endHz = 480.0,
            harmonicRatio = 2.0,
            amplitude = 0.22,
        )

        OpticsSfxCue.ACTION_REJECTED -> renderDoublePulse(
            firstHz = 260.0,
            secondHz = 195.0,
            pulseMs = 58,
            gapMs = 28,
            amplitude = 0.22,
        )
    }

    private fun renderSweep(
        durationMs: Int,
        startHz: Double,
        endHz: Double,
        harmonicRatio: Double,
        amplitude: Double,
    ): ShortArray {
        val count = (SAMPLE_RATE_HZ * durationMs) / 1000
        val out = ShortArray(count)
        var phase = 0.0
        var phase2 = 0.0
        for (i in 0 until count) {
            val t = i.toDouble() / count.coerceAtLeast(1)
            val freq = startHz + (endHz - startHz) * t
            phase += 2.0 * PI * freq / SAMPLE_RATE_HZ
            phase2 += 2.0 * PI * (freq * harmonicRatio) / SAMPLE_RATE_HZ
            val env = adsrEnvelope(t)
            val sample = (0.72 * sin(phase) + 0.28 * sin(phase2)) * env * amplitude
            out[i] = (sample * Short.MAX_VALUE).toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt()).toShort()
        }
        return out
    }

    private fun renderChord(
        durationMs: Int,
        freqsHz: DoubleArray,
        staggerMs: Double,
        amplitude: Double,
    ): ShortArray {
        val count = (SAMPLE_RATE_HZ * durationMs) / 1000
        val out = ShortArray(count)
        for (i in 0 until count) {
            val timeMs = (i * 1000.0) / SAMPLE_RATE_HZ
            var sum = 0.0
            for (idx in freqsHz.indices) {
                val localMs = timeMs - idx * staggerMs
                if (localMs >= 0.0) {
                    val localNorm = (localMs / (durationMs - idx * staggerMs).coerceAtLeast(10.0)).coerceIn(0.0, 1.0)
                    val env = adsrEnvelope(localNorm)
                    sum += sin(2.0 * PI * freqsHz[idx] * (localMs / 1000.0)) * env
                }
            }
            val sample = (sum / freqsHz.size.coerceAtLeast(1)) * amplitude
            out[i] = (sample * Short.MAX_VALUE).toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt()).toShort()
        }
        return out
    }

    private fun renderDoublePulse(
        firstHz: Double,
        secondHz: Double,
        pulseMs: Int,
        gapMs: Int,
        amplitude: Double,
    ): ShortArray {
        val p1 = (SAMPLE_RATE_HZ * pulseMs) / 1000
        val gap = (SAMPLE_RATE_HZ * gapMs) / 1000
        val total = p1 * 2 + gap
        val out = ShortArray(total)
        for (i in 0 until p1) {
            val t = i.toDouble() / p1.coerceAtLeast(1)
            val s = sin(2.0 * PI * firstHz * i / SAMPLE_RATE_HZ) * adsrEnvelope(t) * amplitude
            out[i] = (s * Short.MAX_VALUE).toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt()).toShort()
        }
        val offset = p1 + gap
        for (i in 0 until p1) {
            val t = i.toDouble() / p1.coerceAtLeast(1)
            val s = sin(2.0 * PI * secondHz * i / SAMPLE_RATE_HZ) * adsrEnvelope(t) * amplitude
            out[offset + i] = (s * Short.MAX_VALUE).toInt().coerceIn(Short.MIN_VALUE.toInt(), Short.MAX_VALUE.toInt()).toShort()
        }
        return out
    }

    private fun adsrEnvelope(t: Double): Double {
        val attack = (t / 0.08).coerceIn(0.0, 1.0)
        val decay = exp(-3.2 * t)
        val tail = ((1.0 - t) / 0.12).coerceIn(0.0, 1.0)
        return attack * decay * tail
    }
}

/**
 * Procedural Android AudioTrack SFX engine running on a single low-priority background executor.
 */
class TacticalSfxEngine {
    private val muted = AtomicBoolean(false)
    private val executor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "netsight-sfx").apply { isDaemon = true }
    }

    var isMuted: Boolean
        get() = muted.get()
        set(value) {
            muted.set(value)
        }

    fun play(cue: OpticsSfxCue?) {
        if (cue == null || muted.get()) return
        executor.execute {
            runCatching {
                val pcm = TacticalWaveformSynth.synthesize(cue)
                val byteCount = pcm.size * 2
                val minBuf = AudioTrack.getMinBufferSize(
                    TacticalWaveformSynth.SAMPLE_RATE_HZ,
                    AudioFormat.CHANNEL_OUT_MONO,
                    AudioFormat.ENCODING_PCM_16BIT,
                ).coerceAtLeast(byteCount)

                val track = AudioTrack.Builder()
                    .setAudioAttributes(
                        AudioAttributes.Builder()
                            .setUsage(AudioAttributes.USAGE_ASSISTANCE_SONIFICATION)
                            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                            .build(),
                    )
                    .setAudioFormat(
                        AudioFormat.Builder()
                            .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                            .setSampleRate(TacticalWaveformSynth.SAMPLE_RATE_HZ)
                            .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                            .build(),
                    )
                    .setBufferSizeInBytes(minBuf)
                    .setTransferMode(AudioTrack.MODE_STATIC)
                    .build()

                try {
                    track.write(pcm, 0, pcm.size)
                    track.play()
                    val sleepMs = ((pcm.size * 1000L) / TacticalWaveformSynth.SAMPLE_RATE_HZ) + 30L
                    Thread.sleep(sleepMs)
                } finally {
                    runCatching { track.stop() }
                    track.release()
                }
            }
        }
    }

    fun release() {
        executor.shutdownNow()
    }
}
