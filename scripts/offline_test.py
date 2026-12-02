"""Run inside `unshare -Urn` on Linux: enable loopback and require no egress."""
import errno
import fcntl
import os
import socket
import struct
import subprocess

# Use ioctl because some constrained hosts prohibit netlink sockets.
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as control:
    fcntl.ioctl(control, 0x8914, struct.pack("16sh", b"lo", 1))
with socket.socket() as probe:
    probe.settimeout(0.5)
    try:
        probe.connect(("192.0.2.1", 443))
    except OSError as error:
        if error.errno != errno.ENETUNREACH:
            raise SystemExit("Expected a network namespace without an external route")
    else:
        raise SystemExit("External route unexpectedly available")
env = dict(os.environ, GOPROXY="off", GOSUMDB="off", GOTOOLCHAIN="local")
print("External route absent; running tests with loopback only", flush=True)
raise SystemExit(subprocess.call(["go", "test", "-count=1", "./..."], env=env))
