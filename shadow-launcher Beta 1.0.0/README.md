# Shadow Launcher 0.1.0

Launcher ligero de Minecraft: Java Edition para Windows 10/11 de 64 bits.

## Probarlo (5 pasos)
1. **Extrae todo el zip** en una carpeta con permisos de escritura y ruta corta, por ejemplo `C:\ShadowLauncher`.
2. Doble clic en `Iniciar.bat`. Si SmartScreen avisa (el .exe no está firmado): *Más información → Ejecutar de todas formas*.
3. Pestaña **Cuenta**: crea un perfil offline (o usa Microsoft, ver abajo).
4. Pestaña **Jugar**: elige versión, loader y perfil.
5. **Iniciar juego**. La primera vez descarga el juego, Java y los mods (varios cientos de MB).

Para ver solo el diseño, abre `preview/preview.html` en el navegador (datos simulados).

No necesitas instalar Java: se descarga el que pide cada versión. La interfaz se abre en una ventana de Edge o Chrome.

## Stack
| Opción | Rendimiento | Peso aproximado | Desarrollo |
|---|---|---|---|
| Rust + Tauri | Excelente | 3-10 MB (usa WebView2) | Medio-difícil |
| C#/.NET | Muy bueno | ~1 MB con runtime instalado; decenas de MB autocontenido | Fácil |
| C++ (Qt u otro) | Excelente | Variable, a menudo 20 MB o más | Difícil |
| Python + Qt | Suficiente, arranque lento | 50-150 MB empaquetado | Muy fácil |
| **Go + UI web (esta entrega)** | Muy bueno | ~8 MB, un solo .exe | Fácil |

Los pesos son orientativos. Rust + Tauri es la opción recomendada a largo plazo; esta versión usa Go porque permite compilar un .exe sin dependencias, y la interfaz HTML/CSS/JS se puede reutilizar en Tauri.

## Estado de la versión
**Probado** (pruebas automáticas en Linux con servidores simulados y Java 21): arranque Vanilla, Fabric y NeoForge, dependencias y conflictos de mods, UUID offline, argumentos JVM, limpieza de caché y protección de la API. La interfaz se revisó en Chrome.

**Sin probar:** la ejecución en Windows, las descargas reales de Mojang/Fabric/Quilt/Forge/NeoForge/Modrinth/CurseForge, el inicio de sesión Microsoft y la compilación y uso del mod companion. Trátalo como una primera versión.

## Cuentas
**Offline:** el UUID es el mismo que genera el juego (`OfflinePlayer:<nombre>`). No sirve en servidores con autenticación. El EULA de Minecraft exige tener una licencia del juego.

**Microsoft (Premium):** necesitas tu propio registro de aplicación.
1. En https://portal.azure.com → *Registros de aplicaciones* → *Nuevo registro*, tipo de cuentas que incluya **cuentas personales Microsoft**.
2. En *Autenticación*, activa **Permitir flujos de clientes públicos**.
3. Solicita a Mojang acceso a la API: https://aka.ms/mce-reviewappid. Sin aprobación, el inicio de sesión devuelve error 403.
4. Copia el *Id. de aplicación (cliente)* en **Ajustes**.

El token de renovación se cifra con DPAPI de Windows.

## CurseForge
Pide una clave en https://console.curseforge.com y pégala en **Ajustes** (se guarda en texto plano en `config/launcher.json`; no compartas ese archivo). Algunos autores no permiten descargas desde otros launchers. Modrinth funciona sin clave.

## Menú dentro del juego (mod companion)
El zip incluye el **código fuente**, no los .jar compilados. Está hecho para **Minecraft 26.4.x** con Fabric (también Quilt, sin verificar) o NeoForge (en beta para 26.4).

Para compilarlo, elige una opción:
- **Local:** instala JDK 25 y Gradle 9.8+, y ejecuta `scripts\compilar-companion.bat`.
- **GitHub:** sube el proyecto a un repositorio, ejecuta *Actions → companion* y copia los .jar en `companion\dist\`.

El launcher copia el jar a la instancia al iniciar. La tecla (por defecto `RSHIFT`) se cambia en **Ajustes** y se guarda en `config/launcher.json` y en `instances/<id>/config/shadow-companion.json`. El menú ajusta distancia de renderizado, VSync y sombras; usa el fondo estándar de Minecraft, que es translúcido.

Otras versiones de Minecraft necesitan adaptar el mod (las API cambian entre versiones).

## Carpetas
```
ShadowLauncher.exe      Iniciar.bat
config/launcher.json    Configuración
catalog/catalog.json    Catálogo de optimización (editable)
instances/26.4-fabric/  mods config saves resourcepacks shaderpacks logs
data/                   Juego, Java, librerías y caché compartidos
cmd/ internal/ web/     Código fuente
companion/              Mod del menú
tests/                  go test ./...
```

## Mods de optimización
El catálogo define candidatos por familia de versión y loader. Al instalar, se consulta Modrinth: los que no tengan versión compatible se omiten y aparecen en *Actividad*. No se combinan Sodium con Embeddium/OptiFine ni Lithium con Canary.

Si el juego falla tras instalar mods, quítalos desde la pestaña **Mods** y desactiva la instalación automática en **Ajustes**.

## Perfiles y memoria
| Perfil | Renderizado / simulación | Límite FPS | Extra |
|---|---|---|---|
| FPS máximo | 8 / 6 | Sin límite | Sin sombras de entidades |
| Balanceado | 12 / 8 | 144 | — |
| Gama baja | 6 / 5 | 60 | Menos RAM |

Se aplican al cambiar de perfil. ZGC se elige solo con Java 21+, 6 GB de heap y 8 hilos o más; en los demás casos, G1GC.

## Problemas comunes
- **El juego se cierra:** revisa `instances/<id>/logs/launcher-output.log`.
- **Falla Forge o NeoForge:** revisa `data/installer.log`.
- **Cambiar la versión del loader:** borra `instances/<id>/loader.json`.
