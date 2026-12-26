"""Make Mopidy-Iris 3.70.0 load on Mopidy 4.

Mopidy 4 removed mopidy.models.serialize, so the import in Iris fails and /iris/ answers 404.
Fixed upstream in jaedb/Iris 4954f6de54, not released yet: delete this patch once
requirements.txt pins an Iris release with that commit (the build then fails here).
"""

import importlib.util
import pathlib
import sys

OLD = "from mopidy.models.serialize import ModelJSONEncoder\n"
NEW = """

class ModelJSONEncoder(json.JSONEncoder):
    def default(self, obj):
        if hasattr(obj, "serialize"):
            return obj.serialize()
        return super().default(obj)


"""

core_py = pathlib.Path(importlib.util.find_spec("mopidy_iris").origin).with_name(
    "core.py"
)
source = core_py.read_text(encoding="utf-8")
if source.count(OLD) != 1:
    sys.exit(f"{core_py}: serialize import not found, this patch is no longer needed")
core_py.write_text(source.replace(OLD, NEW), encoding="utf-8")
print(f"Patched {core_py}")
