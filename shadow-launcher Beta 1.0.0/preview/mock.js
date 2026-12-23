// Datos simulados: la vista previa no descarga ni ejecuta nada.
(() => {
  const why = { sodium: "Motor de renderizado: más FPS", lithium: "Optimiza la lógica del juego", "ferrite-core": "Reduce el consumo de RAM",
    immediatelyfast: "Acelera HUD, texto y entidades", entityculling: "No dibuja entidades ocultas", modernfix: "Arranque más rápido y menos memoria" };
  const st = { config: { minecraftVersion: "", loader: "fabric", preset: "balanced", ramMB: 0, overlayKey: "RSHIFT", gc: "auto", javaPath: "",
      microsoftClientId: "", curseforgeApiKey: "", autoInstallOptimization: true, gameWidth: 1280, gameHeight: 720 },
    account: null, installed: {}, busy: "", running: false, error: "", logs: ["Vista previa: los datos son simulados"] };
  const log = m => st.logs.push(new Date().toLocaleTimeString() + " " + m);
  window.shadowMock = async (path, body) => {
    const [p] = path.split("?");
    if (p === "state") return { ...st, suggestions: st.config.loader === "vanilla" ? [] : Object.entries(why).map(([slug, w]) => ({ slug, why: w })) };
    if (p === "versions") return ["26.4.1", "26.4", "26.3", "26.2", "26.1.2", "1.21.11", "1.21.1", "1.20.1", "1.19.2", "1.18.2", "1.16.5"];
    if (p === "loader-version") return { version: "(versión simulada)" };
    if (p === "jvm") return { flags: ["-Xms2048M", "-Xmx4096M", "-XX:+UseG1GC", "-XX:MaxGCPauseMillis=50"] };
    if (p === "config") Object.assign(st.config, body);
    else if (p === "account/offline") {
      if (!/^\w{3,16}$/.test(body.name)) throw new Error("el nombre debe tener 3-16 letras, números o _");
      st.account = { type: "offline", name: body.name, uuid: "(se calcula en el launcher)" };
    } else if (p === "account/logout") st.account = null;
    else if (p === "account/microsoft") return { code: "EJEMPLO", url: "microsoft.com/link" };
    else if (p === "mods/search") return ["Sodium", "Lithium", "Iris Shaders"].map(t => ({ id: t, title: t, description: "Resultado de ejemplo" }));
    else if (p === "mods/install") { st.installed["modrinth:" + body.id] = { title: body.id, file: body.id.toLowerCase().replace(/ /g, "-") + ".jar" }; log("Instalado (simulado): " + body.id); }
    else if (p === "mods/remove") delete st.installed[body.key];
    else if (p === "optimize") { for (const s of Object.keys(why)) st.installed[s] = { title: s, file: s + ".jar" }; log("Catálogo instalado (simulado)"); }
    else if (p === "launch") log(st.account ? "Aquí se iniciaría el juego (simulado)" : "Primero crea un perfil en la pestaña Cuenta");
    else if (p === "clean") return { bytes: 0 };
    return { ok: true };
  };
})();
