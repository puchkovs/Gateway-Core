#!/usr/bin/env python3
"""Run the process suite in an already-created fresh network namespace."""
import fcntl
import socket
import struct
import subprocess
import sys
from pathlib import Path

interfaces=[line.split(':',1)[0].strip() for line in Path('/proc/net/dev').read_text().splitlines() if ':' in line]
if interfaces != ['lo']:
    raise SystemExit('Expected a fresh loopback-only network namespace')
address='93.184.216.34'
with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as control:
    fcntl.ioctl(control,0x8914,struct.pack('16sh','lo'.encode(),1))
    fcntl.ioctl(control,0x8916,struct.pack('16sH2x4s8x',b'lo:1',socket.AF_INET,socket.inet_aton(address)))
with socket.socket() as test:
    test.bind((address,0))
sys.exit(subprocess.call([sys.executable,'scripts/e2e_alpha.py','--openai-fixture-ip',address,*sys.argv[1:]]))
