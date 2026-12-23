package dev.shadow.companion.fabric;

import dev.shadow.companion.ShadowCompanion;
import net.fabricmc.api.ClientModInitializer;
import net.fabricmc.fabric.api.client.event.lifecycle.v1.ClientTickEvents;
import net.fabricmc.fabric.api.client.keymapping.v1.KeyMappingHelper;
import net.minecraft.client.KeyMapping;
import net.minecraft.resources.Identifier;

public final class ShadowFabric implements ClientModInitializer {
    @Override
    public void onInitializeClient() {
        KeyMapping.Category category = KeyMapping.Category.register(
                Identifier.fromNamespaceAndPath(ShadowCompanion.ID, "main"));
        KeyMappingHelper.registerKeyMapping(ShadowCompanion.createKey(category));
        ClientTickEvents.END_CLIENT_TICK.register(ShadowCompanion::tick);
    }
}
