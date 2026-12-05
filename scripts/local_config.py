#!/usr/bin/env python3
"""Prepare a private Alpha fixture directory using the installed CLI."""
import argparse
import json
import os
import secrets
import subprocess
from pathlib import Path


def prepare(binary, directory, ports, adapter='mock', provider_host='127.0.0.1',
            extra_keys=0, credential_env=None):
    directory = Path(directory).resolve()
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    env = dict(os.environ, GC_KEY_PEPPER=secrets.token_hex(32))
    keys, tokens = [], []
    for i in range(1+extra_keys):
        filename = directory / f'client-{i}.key'
        key = json.loads(subprocess.check_output(
            [str(binary), 'keys', 'create', '--tenant', f'fixture-{i}', '--output-secret-file', str(filename)],
            env=env))
        key['allow_aliases'] = ['chat-local'] if i == 0 else ['other']
        keys.append(key)
        tokens.append(filename.read_text().strip())
    public, management, upstream = ports
    address = f'{provider_host}:{upstream}'
    provider = {'id': 'local', 'adapter': adapter,
                'base_url': ('https://' if adapter == 'openai' else 'http://')+address}
    deployment = {'id': 'text', 'provider': 'local', 'model': 'fixture-model',
                  'capabilities': ['chat', 'text', 'stream'], 'output_cap_max': 128}
    if adapter == 'openai':
        provider['credential'] = {'env': credential_env or 'GC_PROVIDER_TOKEN'}
        deployment['openai_output_cap_field'] = 'max_completion_tokens'
    else:
        provider['network_policy'] = {'allow_exact': [address]}
    config = {'schema_version': 1, 'secrets': {'client_key_pepper': {'env': 'GC_KEY_PEPPER'}}, 'api': {'listen': f'127.0.0.1:{public}'},
              'management': {'listen': f'127.0.0.1:{management}'},
              'logging': {'level': 'error'}, 'keys': keys, 'providers': [provider],
              'deployments': [deployment],
              'aliases': [{'id': 'chat-local', 'strategy': 'static', 'revision': 1,
                           'targets': [{'deployment': 'text', 'priority': 0}]}]}
    if extra_keys:
        config["aliases"].append(dict(config["aliases"][0], id="other"))
    return env, config, tokens


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--binary', type=Path, default=Path('bin/gatewaycore'))
    parser.add_argument('--directory', type=Path, required=True)
    parser.add_argument('--upstream-port', type=int, default=18080)
    args = parser.parse_args()
    os.umask(0o077)
    env, config, _ = prepare(args.binary.resolve(), args.directory, (8080,9090,args.upstream_port))
    pepper = (args.directory / 'pepper').resolve()
    with pepper.open('x') as out:
        out.write(env['GC_KEY_PEPPER']+'\n')
    config['secrets'] = {'client_key_pepper': {'file': str(pepper)}}
    with (args.directory/'gateway.json').open('x') as out:
        json.dump(config,out,indent=2)
