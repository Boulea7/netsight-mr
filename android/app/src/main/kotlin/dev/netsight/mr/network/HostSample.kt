package dev.netsight.mr.network

internal data class HostSample(val receivedAt: Long, val readings: ComputerReadings?)

internal fun List<HostSample>.withSample(sample: HostSample): List<HostSample> {
    // A continuous outage occupies one row, dated at the first failed read.
    if (sample.readings == null && firstOrNull()?.let { it.readings == null } == true) return this
    return listOf(sample) + take(11)
}

internal fun Float?.measuredPercent(): Float? = this?.takeIf { it.isFinite() && it in 0f..100f }
