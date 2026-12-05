#!/usr/bin/env python3
"""Explicit opt-in live text verification without storing provider output."""
import argparse
import json
import os
import subprocess
import tempfile
from pathlib import Path

from e2e_alpha import await_ready, payload, port, request
from local_config import prepare


p=argparse.ArgumentParser()
p.add_argument('--binary',type=Path,default=Path('bin/gatewaycore'))
p.add_argument('--provider',choices=['ollama','openai'],required=True)
p.add_argument('--model',required=True)
p.add_argument('--ollama-port',type=int,default=11434)
p.add_argument('--output-cap-field',choices=['max_tokens','max_completion_tokens'],default='max_completion_tokens')
p.add_argument('--allow-paid',action='store_true')
args=p.parse_args()
binary=args.binary.resolve()
openai=args.provider=='openai'
if openai and (not args.allow_paid or not os.environ.get('GC_PROVIDER_TOKEN')):
    p.error('OpenAI requires explicit --allow-paid and GC_PROVIDER_TOKEN')
with tempfile.TemporaryDirectory() as tmp:
    front,management=port(),port()
    env,cfg,keys=prepare(binary,tmp,(front,management,443 if openai else args.ollama_port),
                         args.provider,'api.openai.com' if openai else '127.0.0.1')
    cfg['deployments'][0]['model']=args.model
    if openai:
        cfg['deployments'][0]['openai_output_cap_field']=args.output_cap_field
    file=Path(tmp)/'gateway.json'
    file.write_text(json.dumps(cfg))
    with subprocess.Popen([binary,'serve','--config',file],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL) as process:
        try:
            await_ready(process,management,keys[0])
            route='/v1/chat/completions'
            for streaming in False,True:
                status,body=request(front,route,keys[0],payload('Reply with a short greeting.',stream=streaming))
                if status!=200 or streaming and b'[DONE]' not in body or not streaming and not json.loads(body)['choices']:
                    raise SystemExit(f'Live profile check failed with HTTP {status}')
            print(json.dumps({'provider':args.provider,'live_wire_smoke':'PASS','streaming':True}))
        finally:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
