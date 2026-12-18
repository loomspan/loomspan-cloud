"""Summarize receiver evidence and the recorded transport matrix."""
from cluster import *
import csv

writer=csv.writer(sys.stdout,lineterminator="\n")
phases="base ip stale all repeat worker worker-fixed local host-only".split()
matrix={p:json.loads((state/("fw-"+p+".json")).read_text()) for p in phases}
writer.writerow(["client","route"]+phases)
for client,row in matrix["base"].items():
    assert all(v=="ok" for v in row.values())
    for route in sorted(row):
        writer.writerow([client,route]+[matrix[p][client][route] for p in phases])
for name in ["worker-start","cross","preload","preload-reboot"]:
    path=state/(name+("-execution-engine" if name in ("worker-start","cross") else "")+".log")
    data=path.read_text()
    assert " invoke blocked" in data and " connected" not in data
assert " accepted " not in (state/"preload-cloud.log").read_text()
assert " invoke blocked" in (state/"reboot-after.log").read_text()
print("Receiver-confirmed invocations during unguarded reboot:",
      sum(s.endswith(" invoke") for s in (state/"receiver-after.log").read_text().splitlines()),file=sys.stderr)
