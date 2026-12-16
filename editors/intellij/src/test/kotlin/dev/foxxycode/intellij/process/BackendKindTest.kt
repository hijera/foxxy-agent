package dev.foxxycode.intellij.process

import dev.foxxycode.intellij.binary.FoxxyCodeBinaryResolver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BackendKindTest {
    @Test
    fun detectsCoddyInPathsWithSpaces() {
        assertEquals(BackendKind.CODDY, BackendKind.detect("Usage:\n  C:\\Program Files\\coddy\\coddy.exe serve [flags]\n"))
        assertEquals(BackendKind.CODDY, BackendKind.detect("  /opt/My Tools/coddy http [flags]"))
        assertEquals(BackendKind.FOXXYCODE, BackendKind.detect("Try /opt/My Tools/coddy http for details"))
    }

    @Test
    fun `detects coddy from its http usage line`() {
        assertEquals(BackendKind.CODDY, BackendKind.detect("Usage:\n  coddy http [flags]\n"))
        assertEquals(BackendKind.CODDY, BackendKind.detect("  C:\\Tools\\coddy.exe http [flags]\n"))
        assertEquals(BackendKind.CODDY, BackendKind.detect("Usage:\n  C:\\Tools\\coddy.exe serve [flags]\n"))
    }

    @Test
    fun `foxxycode remains the default and a prose mention is not detection`() {
        assertEquals(BackendKind.FOXXYCODE, BackendKind.detect("Usage:\n  foxxycode http [flags]\n"))
        assertEquals(BackendKind.FOXXYCODE, BackendKind.detect("Compatible with coddy-agent\n"))
    }

    @Test
    fun `coddy help accepts both spellings of the extension flag`() {
        assertTrue(FoxxyCodeBinaryResolver.supportsFrontendExtensionsHelp("-add-extension ZIP"))
        assertTrue(FoxxyCodeBinaryResolver.supportsFrontendExtensionsHelp("--add-extension ZIP"))
        assertFalse(FoxxyCodeBinaryResolver.supportsFrontendExtensionsHelp("Usage of serve"))
    }

    @Test
    fun `coddy version floor is enforced`() {
        assertFalse(FoxxyCodeBinaryResolver.supportsCoddyVersion("1.4.59"))
        assertTrue(FoxxyCodeBinaryResolver.supportsCoddyVersion("1.4.60"))
        assertTrue(FoxxyCodeBinaryResolver.supportsCoddyVersion("2.0.0"))
        assertFalse(FoxxyCodeBinaryResolver.supportsCoddyVersion("development"))
    }

    @Test
    fun `startup message keys name the actual backend`() {
        assertEquals("process.status.startingCoddy", BackendKind.CODDY.messageKey("process.status.starting"))
        assertEquals("process.status.restartingCoddy", BackendKind.CODDY.messageKey("process.status.restarting"))
        assertEquals("process.status.starting", BackendKind.FOXXYCODE.messageKey("process.status.starting"))
        assertEquals("process.status.restarting", BackendKind.FOXXYCODE.messageKey("process.status.restarting"))
    }
}
