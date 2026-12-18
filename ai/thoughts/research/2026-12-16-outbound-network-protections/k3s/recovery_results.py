"""Compare transitions from independent Cloud, executor and receiver records."""
from cluster import state
import csv, re, sys

def read(tag,part):
    return (state/(tag+"-"+part+".log")).read_text().splitlines()

def segment(tag,part,previous):
    rows=read(tag,part)
    if previous:
        old=read(previous,part)
        assert rows[:len(old)]==old
        rows=rows[len(old):]
    return rows

writer=csv.writer(sys.stdout,lineterminator="\n")
writer.writerow(["phase","first_http_200_index","first_result","last_result","receiver_invoke_count"])
for phase in "initial cross cross-reboot same restart disabled recover loss repair delayed after-delay".split():
    prev={"loss":"recover","repair":"loss","after-delay":"delayed"}.get(phase)
    cloud=segment(phase,"cloud",prev)
    engine=segment(phase,"execution-engine",prev)
    attempts=[s.split()[-1] for s in engine if re.match(r"LAB \d+ invoke ",s)]
    accepted=[s for s in cloud if " accepted " in s and s.endswith(" invoke")]
    calls=[s for s in cloud if " request " in s and " 200/" in s]
    assert attempts and calls
    if not prev:
        assert "200/"+attempts[0] in calls[0]
        assert "published " in "\n".join(cloud) or " recovery " in "\n".join(cloud)
    assert ("connected" in attempts)==bool(accepted)
    assert "200/"+attempts[-1] in calls[-1]
    writer.writerow([phase,calls[0].split()[3] if not prev else "",attempts[0],attempts[-1],len(accepted)])
