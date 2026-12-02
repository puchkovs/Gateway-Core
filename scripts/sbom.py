"""Emit a minimal CycloneDX 1.6 inventory from the actual Go module graph."""
import json
import subprocess
import uuid


def go(*args):
    return subprocess.check_output(["go", *args], text=True)


raw = go("list", "-m", "-json", "all")
decoder = json.JSONDecoder()
modules = []
while raw.strip():
    obj, end = decoder.raw_decode(raw.lstrip())
    modules.append(obj)
    raw = raw.lstrip()[end:]
version = go("env", "GOVERSION").strip()
root = modules.pop(0)
components = [{"type": "library", "name": "Go standard library", "version": version,
               "licenses": [{"license": {"id": "BSD-3-Clause"}}]}]
for module in modules:
    # Adoption must fill an audited license inventory before this list is nonempty.
    raise SystemExit("External dependency requires an audited license entry")
print(json.dumps({
    "bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1,
    "serialNumber": "urn:uuid:" + str(uuid.uuid4()),
    "metadata": {"component": {"type": "application", "name": root["Path"],
                               "version": "development", "licenses": [
                                   {"license": {"id": "MIT"}}]}},
    "components": components,
}, indent=2))
