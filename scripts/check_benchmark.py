#!/usr/bin/env python3
"""Check documented B1 reference thresholds from raw benchmark summary."""
import argparse
import json
import statistics
from pathlib import Path

p=argparse.ArgumentParser()
p.add_argument('summary',type=Path)
p.add_argument('--output',type=Path,required=True)
a=p.parse_args()
data=json.loads(a.summary.read_text())
assert data['profile']=='B1', 'B1 summary required'
expected={(c,d,r,t) for c in (1,8,32) for d in (0,10) for r in range(5) for t in ('direct','gateway')}
actual={(r['concurrency'],r['delay_ms'],r['repetition'],r['target']) for r in data['runs']}
assert data['measurement_seconds']==60 and data['warmup_seconds']==15 and expected==actual
assert data['reference_laptop']=='OPERATOR_DECLARED', 'Reference laptop must be explicitly identified by operator'
def check(condition):return 'PASS' if condition else 'FAIL'
result={}
for delay in (0,10):
    rows=[r for r in data['paired_overhead'] if r['concurrency']==8 and r['delay_ms']==delay]
    assert len(rows)==5 and all(r['matched_successes']>0 for r in rows)
    p95=statistics.median(r['p95_ms'] for r in rows)
    p99=statistics.median(r['p99_ms'] for r in rows)
    result[f'B1_C8_delay_{delay}']=dict(p95_ms=p95,p99_ms=p99,status=check(p95<=10 and p99<=25))
c32=[r for r in data['runs'] if r['concurrency']==32 and r['target']=='gateway']
peak=max(r['gateway_peak_rss_bytes'] for r in c32)
result['B1_C32_RSS']=dict(peak_bytes=peak,status=check(0<peak<=512*1024**2))
combined=max(r['combined_peak_rss_bytes'] for r in data['runs'])
result['B1_combined_RSS']=dict(peak_bytes=combined,status=check(0<combined<=2*1024**3))
result['passed']=all(r['status']=='PASS' for r in result.values())
a.output.write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result,indent=2))
raise SystemExit(0 if result['passed'] else 1)
