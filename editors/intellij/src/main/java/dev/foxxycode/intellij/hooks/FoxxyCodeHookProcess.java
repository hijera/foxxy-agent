package dev.foxxycode.intellij.hooks;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;

/** Dependency-free Coddy command-hook process. */
public final class FoxxyCodeHookProcess {
    private FoxxyCodeHookProcess() {}

    public static void main(String[] args) {
        if (args.length < 2) return;
        HttpURLConnection connection = null;
        boolean delivered = false;
        byte[] payload = new byte[0];
        try {
            String token = Files.readString(Path.of(args[1]), StandardCharsets.UTF_8).trim();
            payload = readAll(System.in);
            connection = (HttpURLConnection) URI.create(args[0]).toURL().openConnection();
            connection.setRequestMethod("POST");
            connection.setConnectTimeout(3000);
            connection.setReadTimeout(58000);
            connection.setDoOutput(true);
            connection.setRequestProperty("Content-Type", "application/json");
            connection.setRequestProperty("X-FoxxyCode-Token", token);
            connection.setFixedLengthStreamingMode(payload.length);
            try (OutputStream out = connection.getOutputStream()) {
                delivered = true;
                out.write(payload);
            }
            if (connection.getResponseCode() != 200) {
                unknownOutcome(payload);
                return;
            }
            try (InputStream in = connection.getInputStream()) {
                // The IDE sends a fixed-length JSON object. Never publish a prefix:
                // the runner must see either the entire answer or an unknown outcome.
                byte[] answer = readAll(in);
                if (answer.length < 2 || answer.length != connection.getContentLengthLong()
                        || answer[0] != '{' || answer[answer.length - 1] != '}') {
                    unknownOutcome(payload);
                    return;
                }
                System.out.write(answer);
            }
        } catch (Exception ignored) {
            unknownOutcome(delivered ? payload : new byte[0]);
        } finally {
            if (connection != null) connection.disconnect();
        }
    }

    private static void unknownOutcome(byte[] payload) {
        String text = new String(payload, StandardCharsets.UTF_8);
        if (!text.matches("(?s).*\\\"hook_event_name\\\"\\s*:\\s*\\\"ToolExecute\\\".*")) return;
        System.out.print("{\"hookSpecificOutput\":{\"hookEventName\":\"ToolExecute\",\"handled\":true," +
            "\"toolError\":\"IDE hook outcome is unknown; inspect the file effect before retrying\"}}");
    }

    private static byte[] readAll(InputStream in) throws IOException {
        return in.readAllBytes();
    }
}
