package dev.shadow.companion.neoforge;

import dev.shadow.companion.ShadowCompanion;
import net.minecraft.client.KeyMapping;
import net.minecraft.client.Minecraft;
import net.minecraft.resources.Identifier;
import net.neoforged.api.distmarker.Dist;
import net.neoforged.bus.api.IEventBus;
import net.neoforged.fml.common.Mod;
import net.neoforged.neoforge.client.event.ClientTickEvent;
import net.neoforged.neoforge.client.event.RegisterKeyMappingsEvent;
import net.neoforged.neoforge.common.NeoForge;

@Mod(value = ShadowCompanion.ID, dist = Dist.CLIENT)
public final class ShadowNeoForge {
    public ShadowNeoForge(IEventBus modBus) {
        modBus.addListener(RegisterKeyMappingsEvent.class, event -> {
            KeyMapping.Category category = new KeyMapping.Category(
                    Identifier.fromNamespaceAndPath(ShadowCompanion.ID, "main"));
            event.registerCategory(category);
            event.register(ShadowCompanion.createKey(category));
        });
        NeoForge.EVENT_BUS.addListener(ClientTickEvent.Post.class, event -> {
            if (ShadowCompanion.menuKey != null) ShadowCompanion.tick(Minecraft.getInstance());
        });
    }
}
