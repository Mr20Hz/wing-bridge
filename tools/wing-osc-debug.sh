#!/usr/bin/env bash
set -euo pipefail
python3 -u - "${1:-192.168.178.22}" "${2:-2223}" <<'PY' | tee wing-osc-debug.log
import socket
import sys
import time

host, port = sys.argv[1], int(sys.argv[2])
print(f'WING OSC target: {host}:{port}')
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
    for path in ['/ch/1/name', '/ch/1/col', '/ch/1/fdr', '/ch/1/pan', '/ch/2/name', '/ch/2/col', '/ch/1']:
        msg = path.encode() + b'\0'
        msg += b'\0' * (-len(msg) % 4)
        print('\nQUERY:', path)
        s.sendto(msg, (host, port))
        deadline = time.monotonic() + 1
        count = 0
        while time.monotonic() < deadline:
            s.settimeout(max(0.001, deadline - time.monotonic()))
            try:
                data, addr = s.recvfrom(65535)
            except socket.timeout:
                break
            count += 1
            print('FROM:', addr)
            print('RAW:', repr(data))
            print('HEX:', data.hex(' '))
        if not count:
            print('NO RESPONSE')
PY
