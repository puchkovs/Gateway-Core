#!/usr/bin/env python3
"""Exercise the actual Alpha binary with counted HTTP/TLS fixtures."""
import argparse
import http.client
import json
import os
import signal
import socket
import ssl
import subprocess
import tempfile
import threading
import time
from pathlib import Path

from alpha_fixture import Fixture
from local_config import prepare


def port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1',0))
        return sock.getsockname()[1]


def request(address, route, token=None, body=None, hold=False, extra_headers=None):
    conn = http.client.HTTPConnection('127.0.0.1', address, timeout=3)
    headers = {'Authorization': 'Bearer '+token} if token else {}
    if extra_headers:
        headers.update(extra_headers)
    if body is not None:
        headers['Content-Type'] = 'application/json'
    conn.request('POST' if body is not None else 'GET', route, body, headers)
    response = conn.getresponse()
    if hold:
        return response, conn
    try:
        return response.status, response.read()
    finally:
        conn.close()


def payload(prompt='fixture question', stream=False, **fields):
    return json.dumps(dict(model='chat-local', messages=[dict(role='user',content=prompt)],
                           max_tokens=16, stream=stream, **fields))


def await_ready(proc, address, key):
    until = time.monotonic()+3
    while time.monotonic()<until:
        if proc.poll() is not None:
            raise AssertionError('gateway exited during startup')
        try:
            if request(address,'/readyz',key)[0]==200:
                return
        except OSError:
            time.sleep(.01)
    raise AssertionError('startup timed out')


def execute(binary, adapter, public_ip, results):
    upstream = '127.0.0.1' if adapter!='openai' else public_ip
    with tempfile.TemporaryDirectory() as tmp, Fixture((upstream,0)) as fixture:
        folder=Path(tmp)
        http,mgmt=port(),port()
        env,cfg,keys=prepare(binary,folder,(http,mgmt,fixture.server_port),adapter,upstream,extra_keys=1)
        if adapter=='openai':
            cert,key=folder/'ca.pem',folder/'tls-key.pem'
            subprocess.run(['openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','1',
                            '-subj','/CN=Gateway Core local fixture',
                            '-addext','subjectAltName=IP:'+upstream,
                            '-keyout',str(key),'-out',str(cert)],check=True,
                           stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            tls=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            tls.load_cert_chain(cert,key)
            fixture.socket=tls.wrap_socket(fixture.socket,server_side=True)
            env.update(SSL_CERT_FILE=str(cert),GC_PROVIDER_TOKEN='local-wire-only')
        cfg['shutdown']={'drain_ms':80,'cleanup_ms':400,'total_ms':600}
        if adapter=='mock':
            dead='127.0.0.1:'+str(port())
            cfg['providers'].insert(0,{'id':'refused','adapter':'mock','base_url':'http://'+dead,
                                       'network_policy':{'allow_exact':[dead]}})
            cfg['deployments'].append(dict(cfg['deployments'][0],id='refused',provider='refused'))
            cfg['aliases'][0].update(strategy='priority',targets=[
                {'deployment':'refused','priority':0},{'deployment':'text','priority':1}])
            cfg['limits']={'rpm_per_key':4}
            cfg['admission']={'active_global':1,'active_tenant':1,'per_deployment':1,
                              'queue_global':0,'queue_tenant':0}
        config=folder/'gateway.json'
        config.write_text(json.dumps(cfg))
        subprocess.run([binary,'config','validate','--config',config],check=True,stdout=subprocess.DEVNULL)
        thread=threading.Thread(target=fixture.serve_forever,daemon=True)
        thread.start()
        management_conflict=socket.socket()
        try:
            management_conflict.bind(('127.0.0.1',mgmt))
            management_conflict.listen()
            failure=subprocess.run([binary,'serve','--config',config],env=env,capture_output=True,timeout=3)
            assert failure.returncode==1 and b'management_bind_failed' in failure.stderr
            # The public bind must be released after partial startup failure.
            with socket.socket() as probe:
                probe.bind(('127.0.0.1',http))
        finally:
            management_conflict.close()
        proc=subprocess.Popen([binary,'serve','--config',config],env=env,stdout=subprocess.DEVNULL,
                              stderr=subprocess.DEVNULL)
        try:
            await_ready(proc,mgmt,keys[0])
            assert request(http,'/healthz')[0]==200
            assert request(http,'/metrics',keys[0])[0]==404
            assert request(mgmt,'/metrics')[0]==401
            status,models=request(http,'/v1/models',keys[0])
            assert status==200 and b'chat-local' in models and b'fixture-model' not in models
            route='/v1/chat/completions'
            assert request(http,route,None,payload())[0]==401
            assert request(http,route,keys[1],payload())[0]==403
            assert request(http,route,keys[0],'{')[0]==400
            assert request(http,route,keys[0],payload(temperature=.2))[0]==400
            assert fixture.counter==0
            status,body=request(http,route,keys[0],payload())
            assert status==200 and json.loads(body)['model']=='chat-local'
            status,sse=request(http,route,keys[0],payload(stream=True,stream_options={'include_usage':True}))
            assert status==200 and sse.count(b'[DONE]')==1 and b'"total_tokens":12' in sse
            if adapter=='mock':
                assert request(http,route,keys[0],payload('fixture status 503'))[0]==502
                assert fixture.counter==3
                status,body=request(http,route,keys[0],payload('fixture truncate stream',stream=True))
                assert status==200 and b'stream_interrupted' in body and b'[DONE]' not in body
                assert request(http,route,keys[0],payload())[0]==429
                assert fixture.counter==4
            status,metrics=request(mgmt,'/metrics',keys[0])
            assert status==200 and b'gateway_attempts_total' in metrics and b'gateway_usage_tokens_total' in metrics
            assert b'fixture-model' not in metrics and keys[0].encode() not in metrics
            if adapter=='mock':
                assert b'gateway_fallbacks_total 4' in metrics and b'gateway_attempts_total 4' in metrics
            context=None
            if adapter=='ollama':
                deadline_response,deadline_conn=request(
                    http,route,keys[0],payload('fixture stall stream',stream=True),hold=True,
                    extra_headers={'X-Gateway-Timeout-Ms':'100'})
                try:
                    body=deadline_response.read()
                except http.client.IncompleteRead as exc:
                    # At the overall write deadline, clean chunk closure is not guaranteed.
                    body=exc.partial
                finally:
                    deadline_conn.close()
                assert deadline_response.status==200 and b'[DONE]' not in body and fixture.cancelled.wait(1)
                fixture.cancelled.clear()
                fixture.entered.clear()
                context=request(http,route,keys[0],payload('fixture stall stream',stream=True),hold=True)
                assert context[0].status==200 and fixture.entered.wait(1)
            proc.send_signal(signal.SIGTERM if adapter!='openai' else signal.SIGINT)
            if adapter=='ollama':
                proc.send_signal(signal.SIGINT)
                assert fixture.cancelled.wait(2)
                context[1].close()
            assert proc.wait(timeout=3)==0
            results[adapter]={'status':'PASS','provider_hits':fixture.counter,'signal':'SIGINT' if adapter=='openai' else 'SIGTERM'}
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=3)
            fixture.shutdown()
            thread.join(timeout=3)


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--binary',type=Path,default=Path('bin/gatewaycore'))
    parser.add_argument('--openai-fixture-ip',help='IP bound to loopback in an isolated test namespace')
    args=parser.parse_args()
    results={}
    for adapter in ('mock','ollama','openai'):
        if adapter=='openai' and not args.openai_fixture_ip:
            results[adapter]={'status':'NOT_RUN','reason':'isolated fixture IP required'}
            continue
        execute(args.binary.resolve(),adapter,args.openai_fixture_ip,results)
    print(json.dumps(results,indent=2))
