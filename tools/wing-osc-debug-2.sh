#!/usr/bin/env bash
set -euo pipefail
python3 - "${1:-192.168.178.22}" <<'PY' | tee wing-osc-debug-2.log
import socket,sys,struct
host=sys.argv[1]
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)
s.settimeout(0.5)
def string(d,p):
    e=d.index(b'\0',p)
    return d[p:e].decode('utf-8',errors='replace'),(e+4)&~3
for n in range(1,17):
    for key in ('name','$name','col','$col','$icon'):
        path=f'/ch/{n}/{key}'
        msg=path.encode()+b'\0'; msg+=b'\0'*(-len(msg)%4)
        s.sendto(msg,(host,2223))
        try:
            while True:
                d,addr=s.recvfrom(65535)
                a,p=string(d,0)
                if a!=path: continue
                t,p=string(d,p); vals=[]
                for c in t[1:]:
                    if c=='s': v,p=string(d,p)
                    elif c in 'fi': v=struct.unpack_from('>'+c,d,p)[0]; p+=4
                    else: raise ValueError('unknown type '+c)
                    vals.append(v)
                print(a,t,repr(vals),'HEX:',d.hex(' '),flush=True)
                break
        except socket.timeout: print(path,'TIMEOUT',flush=True)
        except (ValueError,struct.error) as e: print(path,repr(e),d.hex(' '),flush=True)
s.close()
PY
