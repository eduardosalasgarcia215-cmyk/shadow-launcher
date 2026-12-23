package dev.shadow.companion;

import java.util.function.Supplier;
import net.minecraft.client.Options;
import net.minecraft.client.gui.components.Button;
import net.minecraft.client.gui.components.StringWidget;
import net.minecraft.client.gui.screens.Screen;
import net.minecraft.client.input.KeyEvent;
import net.minecraft.network.chat.Component;

/** Menú emergente con ajustes rápidos de rendimiento. */
public final class ShadowMenuScreen extends Screen {
    private static final int[] DISTANCES = {4, 6, 8, 12, 16};
    private int row;

    public ShadowMenuScreen() {
        super(Component.literal("Shadow Launcher"));
    }

    @Override
    protected void init() {
        row = height / 2 - 62;
        addRenderableWidget(new StringWidget(width / 2 - 100, row - 20, 200, 12, title, font));
        Options o = minecraft.options;
        option(() -> "Distancia de renderizado: " + o.renderDistance().get(), () -> {
            int current = o.renderDistance().get(), next = DISTANCES[0];
            for (int d : DISTANCES) {
                if (d > current) {
                    next = d;
                    break;
                }
            }
            o.renderDistance().set(next);
        });
        option(() -> "VSync: " + yes(o.enableVsync().get()), () -> o.enableVsync().set(!o.enableVsync().get()));
        option(() -> "Sombras de entidades: " + yes(o.entityShadows().get()),
                () -> o.entityShadows().set(!o.entityShadows().get()));
        option(() -> "Cerrar", this::onClose);
    }

    private static String yes(boolean b) {
        return b ? "Sí" : "No";
    }

    private void option(Supplier<String> label, Runnable action) {
        addRenderableWidget(Button.builder(Component.literal(label.get()), button -> {
            action.run();
            button.setMessage(Component.literal(label.get()));
        }).bounds(width / 2 - 100, row, 200, 20).build());
        row += 24;
    }

    @Override
    public boolean keyPressed(KeyEvent event) {
        if (ShadowCompanion.menuKey.matches(event)) {
            onClose();
            return true;
        }
        return super.keyPressed(event);
    }

    @Override
    public void removed() {
        minecraft.options.save();
    }

    @Override
    public boolean isPauseScreen() {
        return false;
    }
}
