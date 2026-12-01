from pathlib import Path
import json
import re
import subprocess

base = Path(__file__).resolve().parent
rows = json.loads((base / "catalog.json").read_text())
codes = [r["code"] for r in rows]
names = [r["name"] for r in rows]
if len(set(codes)) != len(rows) or len(set(names)) != len(rows):
    raise ValueError("duplicate error code or name")
go = "// Code generated from catalog.json. DO NOT EDIT.\npackage errcode\n\nconst (\n"
ts = "// Code generated from catalog.json. DO NOT EDIT.\nexport const ERR_CODE = {\n"
for row in rows:
    name, code = row["name"], row["code"]
    go += f"\t{name} Code = {code}\n"
    key = re.sub(r"(?<=[a-z])(?=[A-Z])", "_", name).upper()
    ts += f"  {key}: {code},\n"
reloads = ", ".join(str(r["code"]) for r in rows if r["reload"])
target = base / "codes.gen.go"
target.write_text(go + ")\n")
subprocess.run(["gofmt", "-w", target], check=True)
(base.parents[3] / "apps/web/src/generated/errorCodes.gen.ts").write_text(
    ts + "} as const\n\n" + f"export const reloadCodes = new Set<number>([{reloads}])\n")
