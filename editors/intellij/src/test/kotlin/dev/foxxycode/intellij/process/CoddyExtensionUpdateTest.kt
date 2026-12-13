package dev.foxxycode.intellij.process

import com.google.gson.JsonObject
import com.google.gson.JsonParser
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.io.Closeable
import java.io.File
import java.net.InetSocketAddress
import java.security.MessageDigest
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class CoddyExtensionUpdateTest {
    @Test
    fun `an old installed extension is replaced and enabled`() {
        ExtensionFixture(row("1.0.0", "old", true)).use { fixture ->
            syncCoddyFrontendExtension(fixture.url, fixture.packageFile)
            assertEquals(listOf("GET", "DELETE", "POST", "PUT"), fixture.calls)
            assertArrayEquals(fixture.packageFile.readBytes(), fixture.uploaded)
            assertEquals(PACKAGE_VERSION, fixture.installed?.get("version")?.asString)
            assertTrue(fixture.installed?.get("enabled")?.asBoolean == true)
        }
    }

    @Test
    fun `the same version and digest are left untouched`() {
        val fixture = ExtensionFixture(null)
        fixture.use {
            fixture.installed = row(PACKAGE_VERSION, fixture.packageSha, true)
            syncCoddyFrontendExtension(fixture.url, fixture.packageFile)
            assertEquals(listOf("GET"), fixture.calls)
        }
    }

    @Test
    fun `a current but disabled extension is only enabled`() {
        val fixture = ExtensionFixture(null)
        fixture.use {
            fixture.installed = row(PACKAGE_VERSION, fixture.packageSha, false)
            syncCoddyFrontendExtension(fixture.url, fixture.packageFile)
            assertEquals(listOf("GET", "PUT"), fixture.calls)
            assertTrue(fixture.installed?.get("enabled")?.asBoolean == true)
        }
    }

    private class ExtensionFixture(initial: JsonObject?) : Closeable {
        val packageFile = createPackage()
        val packageSha = sha256(packageFile.readBytes())
        var installed = initial
        var uploaded: ByteArray? = null
        val calls = mutableListOf<String>()
        private val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val url: String get() = "http://127.0.0.1:${server.address.port}/"

        init {
            server.createContext("/coddy/extensions") { exchange ->
                calls += exchange.requestMethod
                when (exchange.requestMethod) {
                    "GET" -> exchange.answer(200, JsonObject().apply {
                        add("items", com.google.gson.JsonArray().apply { installed?.let(::add) })
                    }.toString())
                    "POST" -> {
                        uploaded = exchange.requestBody.readBytes()
                        installed = row(PACKAGE_VERSION, packageSha, false)
                        exchange.answer(201, installed.toString())
                    }
                    else -> exchange.answer(405, "{}")
                }
            }
            server.createContext("/coddy/extensions/foxxycode-intellij") { exchange ->
                calls += exchange.requestMethod
                when (exchange.requestMethod) {
                    "DELETE" -> {
                        installed = null
                        exchange.answer(204, "")
                    }
                    "PUT" -> {
                        val body = JsonParser.parseString(exchange.requestBody.bufferedReader().readText()).asJsonObject
                        assertEquals(packageSha, body.get("sha256").asString)
                        assertTrue(body.get("enabled").asBoolean)
                        assertTrue(body.get("accept_risk").asBoolean)
                        installed?.addProperty("enabled", true)
                        exchange.answer(200, installed.toString())
                    }
                    else -> exchange.answer(405, "{}")
                }
            }
            server.start()
        }

        override fun close() {
            server.stop(0)
            packageFile.delete()
        }
    }

    companion object {
        private const val PACKAGE_VERSION = "2.0.0"

        private fun row(version: String, sha: String, enabled: Boolean) = JsonObject().apply {
            addProperty("id", "foxxycode-intellij")
            addProperty("version", version)
            addProperty("sha256", sha)
            addProperty("enabled", enabled)
        }

        private fun createPackage(): File {
            val file = File.createTempFile("foxxycode-extension-", ".zip")
            ZipOutputStream(file.outputStream()).use { zip ->
                zip.putNextEntry(ZipEntry("manifest.json"))
                zip.write("""{"api":1,"id":"foxxycode-intellij","name":"Test","version":"$PACKAGE_VERSION","ui":{"entry":"main.js"}}""".toByteArray())
                zip.closeEntry()
                zip.putNextEntry(ZipEntry("main.js"))
                zip.write("export function activate() {}".toByteArray())
                zip.closeEntry()
            }
            return file
        }

        private fun sha256(bytes: ByteArray): String =
            MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
    }
}

private fun HttpExchange.answer(code: Int, body: String) {
    val bytes = body.toByteArray()
    sendResponseHeaders(code, if (code == 204) -1 else bytes.size.toLong())
    if (code != 204) responseBody.use { it.write(bytes) }
    close()
}
