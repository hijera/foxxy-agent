package dev.foxxycode.intellij.process

import com.intellij.execution.process.KillableProcessHandler
import com.intellij.execution.process.ProcessAdapter
import com.intellij.execution.process.ProcessEvent
import com.intellij.execution.process.ProcessOutputTypes
import com.intellij.openapi.util.Key
import java.io.IOException
import java.util.UUID
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

internal enum class BackendActivity {
    IDLE, BUSY, UNKNOWN;

    companion object {
        // A fresh id keeps late replies from satisfying a later check on the same pipe.
        fun probe(handler: KillableProcessHandler): BackendActivity {
            val id = UUID.randomUUID().toString()
            val result = CompletableFuture<BackendActivity>()
            val listener = object : ProcessAdapter() {
                private val pending = StringBuilder()

                override fun onTextAvailable(event: ProcessEvent, outputType: Key<*>) {
                    if (outputType != ProcessOutputTypes.STDOUT) return
                    for (ch in event.text) {
                        if (ch == '\n') {
                            when (pending.toString().trimEnd()) {
                                "foxxycode-status $id idle" -> result.complete(IDLE)
                                "foxxycode-status $id busy" -> result.complete(BUSY)
                            }
                            pending.setLength(0)
                        } else if (pending.length < 128) pending.append(ch)
                    }
                }
            }
            handler.addProcessListener(listener)
            return try {
                val sink = handler.process.outputStream
                sink.write("status $id\n".toByteArray(Charsets.US_ASCII))
                sink.flush()
                result.get(1500, TimeUnit.MILLISECONDS)
            } catch (_: IOException) {
                UNKNOWN
            } catch (_: TimeoutException) {
                UNKNOWN
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
                UNKNOWN
            } finally {
                handler.removeProcessListener(listener)
            }
        }
    }
}
