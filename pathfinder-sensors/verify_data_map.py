#!/usr/bin/env python3
"""Check documented control COPY columns against the actual Go roster."""
import re
from pathlib import Path
root = Path(__file__).resolve().parents[1]
source = (root / "pathfinder-backend/sor/go/sensorsor/project_control_generated.go").read_text()
doc = (root / "docs/SENSOR-DATA-MAP.md").read_text()
expected = {name: re.findall(r'"([^"]+)"', columns)
            for name, columns in re.findall(r'^ "(sensor_observation_[a-z0-9_]+)":\{([^}]+)\},$', source, re.M)}
actual = {}
for name, body in re.findall(r'^### `pathfinder\.(sensor_observation_[a-z0-9_]+)`\n(.*?)(?=^### |^## |\Z)', doc, re.M | re.S):
    assert name not in actual, name
    actual[name] = re.findall(r'^\| `([^\n`]+)` \|', body, re.M)
assert len(expected) == 34, len(expected)
assert actual == expected, "documented control COPY roster mismatch"
print("SENSOR DATA MAP PASS", len(expected), "tables", sum(map(len, expected.values())), "columns")
