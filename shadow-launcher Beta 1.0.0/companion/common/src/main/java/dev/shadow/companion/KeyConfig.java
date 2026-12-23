package dev.shadow.companion;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Lee la tecla elegida en el launcher. No depende de Minecraft. */
public final class KeyConfig {
    public static final String DEFAULT = "key.keyboard.right.shift";
    private static final Pattern KEY = Pattern.compile("\"keyName\"\\s*:\\s*\"(key\\.keyboard\\.[a-z0-9.]+)\"");

    private KeyConfig() {}

    public static String read(Path gameDir) {
        try {
            Matcher m = KEY.matcher(Files.readString(gameDir.resolve("config/shadow-companion.json")));
            if (m.find()) return m.group(1);
        } catch (IOException e) {
            // Sin archivo: se usa la tecla por defecto.
        }
        return DEFAULT;
    }
}
