#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
src=${1:?Pass an ascii-sharks checkout}
test "$(git -C "$src" rev-parse HEAD)" = fff1af0a4d1ba6315d02982bd904b83ca016a14e
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$src/src" "$tmp/src"
# Keep the finer paper grid, muted species pigments and translucent silhouette reproducible.
python3 - "$tmp/src/renderer.ts" <<'PYTHON'
import sys
from pathlib import Path
p=Path(sys.argv[1])
s=p.read_text()
changes = [
    ("clamp(Math.round(width / 124), 8, 13)", "clamp(Math.min(width / 195, height / 60), 2.5, 8)"),
    ("(t - 1) * 0.5", "(t - 1) * 0.64"),
    ("rgba(35,35,35,0.08)", "rgba(35,35,35,0.025)"),
    ("const g = (70 + shade * 80) * dim;", "const g = (45 + shade * 48) * dim;"),
    ("ctx.fillText(set[(key >>> 8) % set.length], x + cw / 2, y + ch / 2 + 1);", """const opacity = ctx.globalAlpha;
        ctx.globalAlpha = opacity * (0.38 + shade * 0.22);
        ctx.fillText(set[(key >>> 8) % set.length], x + cw / 2, y + ch / 2 + 1);
        ctx.globalAlpha = opacity;""")
]
for old, new in changes:
    assert old in s, old
    s = s.replace(old, new)
p.write_text(s)
p = p.with_name("world.ts")
s = p.read_text()
s = s.replace("const first = this.width === 0;", "const oldW = this.width, oldH = this.height;\n    const first = oldW === 0;")
s = s.replace("if (first || this.fish.length === 0)", "if (first)")
s = s.replace("const baseLength = clamp(minSide * 0.44, 170, 430);", "const baseLength = Math.min(minSide * 0.44, 430);")
marker = "    for (const f of this.fish) {"
a = s.index(marker, s.index("  resize("))
s = s[:a] + """    // Preserve the spine and heading while the preview handle moves.
    const side = Math.min(width, height), oldSide = Math.min(oldW, oldH);
    const scale = Math.min(side * 0.44, 430) / Math.min(oldSide * 0.44, 430);
    for (const shark of this.sharks) {
      const headX = shark.nodes[0], headY = shark.nodes[1];
      const x = headX * width / oldW, y = headY * height / oldH;
      for (let n = 0; n < shark.nodes.length; n += 2) {
        shark.nodes[n] = x + (shark.nodes[n] - headX) * scale;
        shark.nodes[n + 1] = y + (shark.nodes[n + 1] - headY) * scale;
      }
      shark.length *= scale;
      shark.orbitRadius *= side / oldSide;
      if (this.contain) this.fitInFrame(shark.nodes, this.insetFor(shark.length));
    }
""" + s[a:]
p.write_text(s)
PYTHON
cp scene.ts "$tmp/"
"${ESBUILD:-esbuild}" "$tmp/scene.ts" --bundle --target=safari16 --format=iife --minify --outfile="$tmp/scene.js"
out=../../Windows/scene.html
cat > "$out" <<'HTML'
<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'"><style>html,body{margin:0;height:100%;overflow:hidden;background:#f8f7f3}canvas{display:block;width:100vw;height:100vh;pointer-events:none}</style></head><body><canvas aria-hidden="true"></canvas><script>
HTML
cat "$tmp/scene.js" >> "$out"
printf '\n</script><!--\n' >> "$out"
cat LICENSE >> "$out"
printf '\n-->\n</body></html>\n' >> "$out"
cp "$out" ../../Assets.xcassets/Ocean.dataset/scene.html
