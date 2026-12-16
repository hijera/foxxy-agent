package dev.foxxycode.intellij.process

/** The HTTP/API dialect of the binary the panel launched. */
enum class BackendKind(val apiPrefix: String) {
    FOXXYCODE("foxxycode"),
    CODDY("coddy"),
    ;

    val hasNativeIdeApi: Boolean get() = this == FOXXYCODE

    fun messageKey(base: String): String = if (this == CODDY) "${base}Coddy" else base

    companion object {
        /**
         * `-v` prints only a number in both projects, so the command's own help is the reliable
         * discriminator. Match the usage line rather than any mention of Coddy in prose.
         */
        fun detect(httpHelp: String): BackendKind {
            // The executable path in Usage is unquoted, even under Program Files.
            val coddyUsage = Regex("""(?im)^[ \t]*(?:[^\s\\/]*[\\/](?:[^\r\n]*[\\/])?)?coddy(?:\.exe)?[ \t]+(?:http|serve)\b""")
            return if (coddyUsage.containsMatchIn(httpHelp)) CODDY else FOXXYCODE
        }
    }
}
