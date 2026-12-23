# Genera preview/preview.html a partir de la interfaz real.
import pathlib
r = pathlib.Path(__file__).resolve().parent.parent
read = lambda p: (r / p).read_text(encoding="utf-8")
html = read("web/index.html")
html = html.replace('<link rel="stylesheet" href="style.css">', "<style>\n" + read("web/style.css") + "</style>")
html = html.replace('<script src="app.js"></script>',
                    "<script>\n" + read("preview/mock.js") + "</script>\n<script>\n" + read("web/app.js") + "</script>")
(r / "preview/preview.html").write_text(html, encoding="utf-8")
