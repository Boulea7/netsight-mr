package dev.netsight.mr.network

import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.InputStream

/**
 * Pure-JVM streaming MJPEG (`multipart/x-mixed-replace`) frame extractor.
 * Dynamically parses `boundary=...` from the HTTP Content-Type header and safely handles both
 * `Content-Length` framed parts and SOI/EOI (`0xFF 0xD8` .. `0xFF 0xD9`) delimited JPEG frames.
 */
object MjpegFrameDecoder {
    private const val MAX_FRAME_BYTES = 4 * 1024 * 1024 // 4 MiB safety cap per frame

    fun parseBoundaryFromContentType(contentType: String?): String? {
        if (contentType.isNullOrBlank()) return null
        val match = Regex("boundary=([^;\\s]+)", RegexOption.IGNORE_CASE).find(contentType) ?: return null
        return match.groupValues[1].trim().trim('"').removePrefix("--").ifBlank { null }
    }

    /**
     * Reads MJPEG frames from [inputStream] until EOF or [shouldContinue] returns false,
     * invoking [onFrame] for each complete JPEG byte array.
     */
    fun readFrames(
        inputStream: InputStream,
        contentType: String? = null,
        shouldContinue: () -> Boolean = { true },
        onFrame: (ByteArray) -> Unit,
    ) {
        val buffered = if (inputStream is BufferedInputStream) {
            inputStream
        } else {
            BufferedInputStream(inputStream, 32 * 1024)
        }
        val boundary = parseBoundaryFromContentType(contentType)
        val boundaryMarker = boundary?.let { "--$it" }

        while (shouldContinue()) {
            val frame = readNextFrame(buffered, boundaryMarker) ?: break
            if (frame.size >= 4 && isJpegSoi(frame, 0)) {
                onFrame(frame)
            }
        }
    }

    private fun readNextFrame(input: BufferedInputStream, boundaryMarker: String?): ByteArray? {
        var contentLength = -1

        // 1. Scan multipart headers until blank line or JPEG SOI marker
        while (true) {
            input.mark(4)
            val b0 = input.read()
            if (b0 == -1) return null
            val b1 = input.read()
            if (b1 == -1) return null
            input.reset()

            if (b0 == 0xFF && b1 == 0xD8) {
                // Reached raw JPEG bytes directly without extra header lines
                break
            }

            val line = readAsciiLine(input) ?: return null
            val trimmed = line.trim()
            if (trimmed.isEmpty()) {
                if (contentLength > 0) break
                // Peek if JPEG follows empty line
                input.mark(2)
                val p0 = input.read()
                val p1 = input.read()
                input.reset()
                if (p0 == 0xFF && p1 == 0xD8) break
                if (p0 == -1) return null
                continue
            }
            if (boundaryMarker != null && trimmed.startsWith(boundaryMarker)) {
                contentLength = -1
                continue
            }
            if (trimmed.startsWith("Content-Length:", ignoreCase = true)) {
                contentLength = trimmed.substringAfter(':').trim().toIntOrNull() ?: -1
            }
        }

        // 2. If Content-Length is valid and bounded, read exact byte count
        if (contentLength in 4..MAX_FRAME_BYTES) {
            val data = ByteArray(contentLength)
            var offset = 0
            while (offset < contentLength) {
                val read = input.read(data, offset, contentLength - offset)
                if (read <= 0) return null
                offset += read
            }
            return data
        }

        // 3. Fallback: scan from JPEG SOI (FF D8) through EOI (FF D9)
        return readUntilJpegEoi(input)
    }

    private fun readUntilJpegEoi(input: BufferedInputStream): ByteArray? {
        val out = ByteArrayOutputStream(64 * 1024)
        var prev = -1
        var started = false
        while (out.size() < MAX_FRAME_BYTES) {
            val b = input.read()
            if (b == -1) return null
            if (!started) {
                if (prev == 0xFF && b == 0xD8) {
                    out.write(0xFF)
                    out.write(0xD8)
                    started = true
                }
                prev = b
                continue
            }
            out.write(b)
            if (prev == 0xFF && b == 0xD9) {
                return out.toByteArray()
            }
            prev = b
        }
        return null
    }

    private fun readAsciiLine(input: BufferedInputStream): String? {
        val sb = StringBuilder(64)
        while (true) {
            val ch = input.read()
            if (ch == -1) {
                return if (sb.isEmpty()) null else sb.toString()
            }
            if (ch == '\n'.code) {
                return sb.toString()
            }
            if (ch != '\r'.code) {
                sb.append(ch.toChar())
            }
            if (sb.length > 1024) {
                return sb.toString()
            }
        }
    }

    private fun isJpegSoi(bytes: ByteArray, offset: Int): Boolean =
        offset + 1 < bytes.size &&
            (bytes[offset].toInt() and 0xFF) == 0xFF &&
            (bytes[offset + 1].toInt() and 0xFF) == 0xD8
}
