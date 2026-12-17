"""Generate the project, optionally using a locally provided Sparkle.framework."""
from pathlib import Path
import subprocess
import tempfile

root = Path(__file__).resolve().parents[1]
if (root / "ThirdParty/Sparkle.framework").is_dir():
    spec = (root / "project.yml").read_text()
    start, end = spec.index("  Sparkle:"), spec.index("  DistortionWavesKit:")
    spec = (spec[:start] + spec[end:]).replace(
        "      - package: Sparkle",
        "      - framework: ThirdParty/Sparkle.framework\n        embed: true",
    )
    with tempfile.NamedTemporaryFile(dir=root, suffix=".yml", mode="w") as temp:
        temp.write(spec)
        temp.flush()
        subprocess.run(["xcodegen", "generate", "--spec", temp.name], cwd=root, check=True)
else:
    subprocess.run(["xcodegen", "generate"], cwd=root, check=True)
