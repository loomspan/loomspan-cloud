"""Compare real invocations and emit the stand-in reachability matrix."""
from cluster import *
import csv

for phase in ("initial","cross","restart","same","combined"):
    prefix="guard-"+phase
    engine=(state/(prefix+"-execution-engine.log")).read_text()
    backend=(state/(prefix+"-cloud.log")).read_text()
    assert engine.startswith("guard-present\nLAB ") and "canary blocked" in engine
    assert "invoke blocked" in engine and " connected" not in engine
    assert "200/blocked" in backend and " accepted " not in backend
    print(phase,next(s for s in backend.splitlines() if "200/blocked" in s),file=sys.stderr)
matrix=json.loads((state/"guard-matrix.json").read_text())
writer=csv.writer(sys.stdout,lineterminator="\n")
writer.writerow(["route",*matrix])
for k in sorted(matrix["engine"]):
    writer.writerow([k,*[row[k] for row in matrix.values()]])
