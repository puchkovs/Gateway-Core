#!/usr/bin/env python3
"""Paired, multi-process Alpha benchmark with raw latency/resource evidence."""
import argparse
import concurrent.futures
import contextlib
import gzip
import hashlib
import hmac
import http.client
import json
import math
import os
import platform
import random
import resource
import subprocess
import sys
import tempfile
import threading
import time
from types import SimpleNamespace
from base64 import urlsafe_b64encode
from pathlib import Path

from e2e_alpha import await_ready, payload, port, request
from local_config import prepare


def percentile(values, p):
    if not values:
        return None
    return sorted(values)[math.ceil(len(values)*p)-1]


def token_pool(config, count, pepper):
    clients=[]
    for i in range(count):
        raw=os.urandom(32)
        kid=os.urandom(16).hex()
        clients.append('gc_live_'+kid+'.'+urlsafe_b64encode(raw).decode().rstrip('='))
        config['keys'].append({'id':kid,'tenant':f'bench-{i}','pepper_version':1,
                               'hash':hmac.digest(pepper.encode(),raw,'sha256').hex(),
                               'allow_aliases':['chat-local']})
    return clients


def proc_sample(proc):
    try:
        row=Path(f'/proc/{proc.pid}/stat').read_text().rsplit(')',1)[1].split()
        rss=int(row[21])*os.sysconf('SC_PAGE_SIZE')
        cpu=(int(row[11])+int(row[12]))/os.sysconf('SC_CLK_TCK')
        return dict(rss_bytes=rss,cpu_seconds=cpu,fds=len(os.listdir(f'/proc/{proc.pid}/fd')))
    except (OSError,ValueError,IndexError):
        return {}


def run_point(addr, route, clients, concurrency, seconds, stream, rate, scenario):
    end=time.monotonic()+seconds
    barrier=threading.Barrier(concurrency)
    prompt={'fault':'fixture status 503','rate-fault':'fixture status 429',
            'drop':'fixture drop','header-stall':'fixture header stall',
            'partial':'fixture truncate stream'}.get(scenario,'x'*1024)
    def worker(index):
        conn=http.client.HTTPConnection('127.0.0.1',addr,timeout=5)
        rows=[]
        barrier.wait()
        n=0
        try:
            while time.monotonic()<end:
                scheduled_ns=time.monotonic_ns()
                if rate:
                    slot=index+n*concurrency
                    scheduled=end-seconds+slot/rate
                    if scheduled>=end:
                        break
                    time.sleep(max(0,scheduled-time.monotonic()))
                    scheduled_ns=int(scheduled*1e9)
                streaming=(n%2==0 if scenario=='mix' else stream)
                data=payload(prompt,streaming)
                start=time.monotonic_ns()
                status=0
                first=None
                count=0
                outcome='transport_error'
                try:
                    headers={'Content-Type':'application/json','Authorization':'Bearer '+clients[(index+n*concurrency)%len(clients)]}
                    conn.request('POST',route,data,headers)
                    response=conn.getresponse()
                    status=response.status
                    outcome='success' if status==200 else 'http_error'
                    if streaming and status==200:
                        for line in response:
                            count+=len(line)
                            if b'"content"' in line and first is None:
                                first=time.monotonic_ns()
                            if scenario=='slow':
                                time.sleep(.02)
                            if scenario=='cancel' and first is not None:
                                outcome='client_cancelled'
                                conn.close()
                                break
                    else:
                        count=len(response.read())
                except (OSError,http.client.HTTPException):
                    conn.close()
                done=time.monotonic_ns()
                rows.append(dict(worker=index,index=n,scheduled_ns=scheduled_ns,start_ns=start,end_ns=done,
                                 status=status,outcome=outcome,bytes=count,
                                 latency_ms=(done-start)/1e6,
                                 ttft_ms=None if first is None else (first-start)/1e6))
                n+=1
                # Preserve a request/arrival cap on the laptop, including faults.
                if rate and n>=10 and sum(row['status']!=200 for row in rows[-10:])>5:
                    break
        finally:
            conn.close()
        return rows
    with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:
        return [r for result in pool.map(worker,range(concurrency)) for r in result]


def wait_fixture(proc,address):
    until=time.monotonic()+5
    while time.monotonic()<until:
        if proc.poll() is not None:
            raise RuntimeError('fixture exited')
        try:
            if request(address,'/healthz')[0]==501:
                return
        except OSError:
            time.sleep(.02)
    raise RuntimeError('fixture startup timeout')


def main(args):
    binary=args.binary.resolve()
    cpus=sorted(os.sched_getaffinity(0))[:4]
    if len(cpus)<4:
        raise SystemExit('Four available CPU IDs are required')
    left,right=','.join(map(str,cpus[:2])),','.join(map(str,cpus[2:]))
    os.sched_setaffinity(0,cpus[2:])
    rng=random.Random(args.seed)
    args.output.mkdir(parents=True,exist_ok=False)
    doc={'mode':'normative_timing' if args.full else 'reduced_local_measurement',
         'reference_laptop':'NOT_RUN' if not args.reference else 'OPERATOR_DECLARED',
         'host':dict(os=platform.platform(),cpu=Path('/proc/cpuinfo').read_text().split('model name',1)[-1].splitlines()[0].strip(),
                     distro=Path('/etc/os-release').read_text().splitlines()[0],memory=Path('/proc/meminfo').read_text().splitlines()[0],kernel=platform.release(),
                     nofile=list(resource.getrlimit(resource.RLIMIT_NOFILE)),gateway_cpu=left,
                     generator_mock_cpu=right,go=subprocess.check_output([binary,'version'],text=True).strip()),
         'command':sys.argv,'warmup_seconds':args.warmup,'measurement_seconds':args.seconds,
         'repeats':args.repeats,'seed':args.seed,'profile':args.profile,'runs':[],'paired_overhead':[]}
    stream=args.profile in ('B4','B8') or args.scenario=='partial'
    gateway_script=Path(__file__).with_name('alpha_fixture.py')
    for latency in args.delay:
        for conc in args.concurrency:
            for repetition in range(args.repeats):
                with tempfile.TemporaryDirectory() as temp:
                    pub,mgmt,up=port(),port(),port()
                    env,cfg,keys=prepare(binary,temp,(pub,mgmt,up))
                    env['GOMAXPROCS']='2'
                    if args.profile=='B2' and args.deployments>1:
                        for index in range(1,args.deployments):
                            cfg['deployments'].append(dict(cfg['deployments'][0],id=f'text-{index:02}'))
                        # Alpha chains contain at most eight targets by specification.
                        cfg['aliases'][0].update(strategy='priority',targets=[
                            {'deployment':d['id'],'priority':i} for i,d in enumerate(cfg['deployments'][:8])])
                    clients=token_pool(cfg,args.key_pool,env['GC_KEY_PEPPER'])
                    path=Path(temp)/'gateway.json'
                    serialized=json.dumps(cfg,separators=(',',':'))
                    path.write_text(serialized)
                    commands={
                        'mock':['taskset','-c',right,sys.executable,str(gateway_script),'--port',str(up),
                                '--delay-ms',str(latency),'--events','100' if stream else '1',
                                '--gap-ms','10' if stream else '0'],
                        'gateway':['taskset','-c',left,str(binary),'serve','--config',str(path)]}
                    with contextlib.ExitStack() as stack:
                        processes={}
                        for name,cmd in commands.items():
                            proc=subprocess.Popen(cmd,env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
                            processes[name]=proc
                            def stop(p=proc):
                                if p.poll() is None:
                                    p.terminate()
                                    try:
                                        p.wait(3)
                                    except subprocess.TimeoutExpired:
                                        p.kill()
                                        p.wait(3)
                            stack.callback(stop)
                        wait_fixture(processes['mock'],up)
                        await_ready(processes['gateway'],mgmt,keys[0])
                        samples={}
                        order=['direct','gateway']
                        if rng.randrange(2):
                            order.reverse()
                        for target in order:
                            addr,route=(up,'/mock/chat') if target=='direct' else (pub,'/v1/chat/completions')
                            if args.warmup:
                                run_point(addr,route,clients,conc,args.warmup,stream,args.rate,args.scenario)
                            _,before=request(up,'/fixture-stats')
                            before=json.loads(before)
                            _,metrics_before=request(mgmt,'/metrics',keys[0])
                            stop_event=threading.Event()
                            timeline=[]
                            def observe():
                                while not stop_event.is_set():
                                    timeline.append(dict(timestamp_ns=time.monotonic_ns(),
                                                         **{k:proc_sample(v) for k,v in processes.items()},
                                                         generator=proc_sample(SimpleNamespace(pid=os.getpid()))))
                                    stop_event.wait(.1)
                            monitor=threading.Thread(target=observe)
                            monitor.start()
                            try:
                                rows=run_point(addr,route,clients,conc,args.seconds,stream,args.rate,args.scenario)
                            finally:
                                stop_event.set()
                                monitor.join()
                            _,after=request(up,'/fixture-stats')
                            after=json.loads(after)
                            _,metrics_after=request(mgmt,'/metrics',keys[0])
                            def metric(raw,name):
                                prefix=name.encode()+b' '
                                return next((int(line.split()[-1]) for line in raw.splitlines() if line.startswith(prefix)),0)
                            connection_count=max(0,after['connections']-before['connections']-1)
                            counted_hits=after['requests']-before['requests']
                            samples[target]=rows
                            prefix=f'{args.profile}-c{conc}-delay{latency}-run{repetition}-{target}'
                            with gzip.open(args.output/f'{prefix}.jsonl.gz','wt') as out:
                                for row in rows:
                                    out.write(json.dumps(row,separators=(',',':'))+'\n')
                            (args.output/f'{prefix}.resources.json').write_text(json.dumps(timeline))
                            successful=[r for r in rows if r['outcome']=='success']
                            totals=[r['latency_ms'] for r in rows]
                            ttft=[r['ttft_ms'] for r in successful if r['ttft_ms'] is not None]
                            gateway_rss=max((s['gateway'].get('rss_bytes',0) for s in timeline),default=0)
                            rss_limit=512*1024**2
                            doc['runs'].append(dict(target=target,concurrency=conc,delay_ms=latency,repetition=repetition,
                                                    requests=len(rows),succeeded=len(successful),throughput_rps=len(rows)/args.seconds,
                                                    latency_ms={str(p):percentile(totals,p) for p in (.5,.95,.99)},
                                                    ttft_ms={str(p):percentile(ttft,p) for p in (.5,.95,.99)},
                                                    gateway_peak_rss_bytes=gateway_rss,peak_rss_under_512_mib=gateway_rss<=rss_limit,
                                                    combined_peak_rss_bytes=max((sum(s[k].get('rss_bytes',0) for k in ('gateway','mock','generator')) for s in timeline),default=0),
                                                    upstream_http_hits=counted_hits,upstream_connections=connection_count,
                                                    upstream_reused_requests=max(0,counted_hits-connection_count),
                                                    gateway_attempt_allocations=metric(metrics_after,'gateway_attempt_allocations_total')-metric(metrics_before,'gateway_attempt_allocations_total'),
                                                    goroutines_after=metric(metrics_after,'gateway_process_goroutines'),
                                                    config_sha256=hashlib.sha256(serialized.encode()).hexdigest(),
                                                    raw_file=prefix+'.jsonl.gz',resource_file=prefix+'.resources.json'))
                            time.sleep(args.cooldown)
                        baseline={(r['worker'],r['index']):r['latency_ms'] for r in samples['direct'] if r['outcome']=='success'}
                        paired=[r['latency_ms']-baseline[(r['worker'],r['index'])]
                                for r in samples['gateway'] if r['outcome']=='success' and (r['worker'],r['index']) in baseline]
                        doc['paired_overhead'].append(dict(concurrency=conc,delay_ms=latency,repetition=repetition,
                                                           matched_successes=len(paired),p50_ms=percentile(paired,.5),
                                                           p95_ms=percentile(paired,.95),p99_ms=percentile(paired,.99)))
                (args.output/'summary.json').write_text(json.dumps(doc,indent=2)+'\n')
    print(json.dumps(doc,indent=2))


if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('--binary',type=Path,default=Path('bin/gatewaycore'))
    p.add_argument('--output',type=Path,required=True)
    p.add_argument('--profile',choices=('B1','B2','B4','B6','B7','B8'),default='B1')
    p.add_argument('--scenario',choices=('normal','slow','cancel','fault','rate-fault','drop','header-stall','partial','mix'),default='normal')
    p.add_argument('--concurrency',type=int,nargs='+',default=[8])
    p.add_argument('--delay',type=int,nargs='+',default=[0])
    p.add_argument('--warmup',type=float,default=1)
    p.add_argument('--seconds',type=float,default=2)
    p.add_argument('--repeats',type=int,default=2)
    p.add_argument('--cooldown',type=float,default=.2)
    p.add_argument('--rate',type=int,default=0)
    p.add_argument('--deployments',type=int,choices=(1,8,64),default=1)
    p.add_argument('--key-pool',type=int,default=256)
    p.add_argument('--seed',type=int,default=5)
    p.add_argument('--full',action='store_true')
    p.add_argument('--reference',action='store_true')
    args=p.parse_args()
    if args.full:
        args.warmup,args.seconds,args.repeats,args.cooldown=15,60,5,10
        if args.profile=='B1':
            args.concurrency,args.delay=[1,8,32],[0,10]
        elif args.profile=='B4':
            args.concurrency=[1,8,32]
        elif args.profile=='B8':
            args.concurrency,args.seconds,args.repeats,args.scenario=[8],1800,1,'mix'
    main(args)
