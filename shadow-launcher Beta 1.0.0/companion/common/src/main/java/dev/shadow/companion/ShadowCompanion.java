package dev.shadow.companion;

import com.mojang.blaze3d.platform.InputConstants;
import net.minecraft.client.KeyMapping;
import net.minecraft.client.Minecraft;

/** Lógica común a Fabric y NeoForge. */
public final class ShadowCompanion {
    public static final String ID = "shadowcompanion";
    public static KeyMapping menuKey;
    private static boolean applied;

    private ShadowCompanion() {}

    public static KeyMapping createKey(KeyMapping.Category category) {
        // Se usa el nombre de la tecla: los códigos numéricos cambian entre versiones.
        menuKey = new KeyMapping("key.shadowcompanion.menu", InputConstants.Type.KEYBOARD,
                InputConstants.getKey(KeyConfig.DEFAULT).getValue(), category);
        return menuKey;
    }

    public static void tick(Minecraft mc) {
        if (!applied) {
            applied = true;
            // La tecla del launcher manda sobre la guardada en options.txt.
            menuKey.setKey(InputConstants.getKey(KeyConfig.read(mc.gameDirectory.toPath())));
            KeyMapping.resetMapping();
            mc.options.save();
        }
        while (menuKey.consumeClick()) {
            if (mc.player != null && mc.gui.screen() == null) {
                mc.gui.setScreen(new ShadowMenuScreen());
            }
        }
    }
}
