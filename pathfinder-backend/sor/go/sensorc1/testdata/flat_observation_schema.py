"""CI-only alternative schema, not an install or migration artifact."""
import sys
from pathlib import Path

sql = Path(sys.argv[1]).read_text()

def replace_exact(old, new):
    global sql
    if sql.count(old) != 1:
        raise ValueError("expected one exact observation partition clause")
    sql = sql.replace(old, new, 1)

# Change only observation partitioning. Preserve all columns, constraints,
# indexes, roles, conntrack partitions and subsequent migrations.
start = sql.index("CREATE TABLE pathfinder.sensor_observation (")
end = sql.index("CREATE TABLE pathfinder.sensor_dns_question (", start)
chunk = sql[start:end]
assert chunk.count(") PARTITION BY RANGE (observed_at);") == 1
sql = sql[:start] + chunk.replace(") PARTITION BY RANGE (observed_at);", ");") + sql[end:]
replace_exact("    observation_name text;\n", "")
replace_exact("        observation_name := format('sensor_observation_%s', to_char(day_start, 'YYYYMMDD'));\n", "")
replace_exact("""        EXECUTE format(
            'CREATE TABLE pathfinder.%I PARTITION OF pathfinder.sensor_observation FOR VALUES FROM (%L) TO (%L)',
            observation_name, day_start, day_start + 1
        );
""", "")
replace_exact("CREATE TABLE pathfinder.sensor_observation_default PARTITION OF pathfinder.sensor_observation DEFAULT;\n", "")
sys.stdout.write(sql)
