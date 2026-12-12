#!/usr/bin/env python3
import argparse, json, socket, struct, time, secrets, sys, threading

def frame(data):
    return b'\xdf\xd3'+data.replace(b'\xdf',b'\xdf\xdf')+b'\xdf\xd1'

def decode(data, report):
    if len(data)!=244 or data[:4]!=report: return None
    return struct.unpack('>120h',data[4:])

def main():
    p=argparse.ArgumentParser(); p.add_argument('--wing'); p.add_argument('--seconds',type=int,default=60); p.add_argument('--self-test',action='store_true'); a=p.parse_args()
    if a.self_test:
        assert frame(b'\xdf')==bytes.fromhex('dfd3dfdfdfd1')
        r=b'abcd'; assert decode(r+struct.pack('>120h',*range(-120,0)),r)==tuple(range(-120,0)); assert decode(b'',r) is None
        print('PASS'); return 0
    host=a.wing or json.load(open('/etc/wing-bridge/config.json'))['Wing'].rsplit(':',1)[0]
    ip=socket.gethostbyname(host); report=struct.pack('>I',secrets.randbelow(0x7fffffff-100)+100)
    with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as u, socket.create_connection((ip,2222),timeout=3) as c:
        u.bind(('',0)); u.settimeout(.25); c.settimeout(2)
        def drain():
            try:
                while c.recv(4096): pass
            except OSError: pass
        threading.Thread(target=drain,daemon=True).start()
        port=u.getsockname()[1]; req=frame(b'\xd4'+report+b'\xdc\xaa\xde'); c.sendall(frame(b'\xd3'+struct.pack('>H',port)))
        print('WING',ip,'UDP',port,'report',report.hex(),flush=True)
        start=time.monotonic(); renew=0; count=0; bad=0
        while time.monotonic()-start<a.seconds:
            now=time.monotonic()
            if now>=renew: c.sendall(req); renew=now+2
            try: data,peer=u.recvfrom(4096)
            except socket.timeout: continue
            vals=decode(data,report) if peer[0]==ip else None
            if vals is None:
                bad+=1; print('unexpected',round(now-start,3),peer,len(data),data[:16].hex(),flush=True); continue
            count+=1; peak=max(vals); idx=vals.index(peak)
            print(json.dumps({'t':round(time.monotonic()-start,3),'peak_bin':idx,'peak_raw':peak,'raw':vals}),flush=True)
        print('SUMMARY valid=%d unexpected=%d seconds=%.2f'%(count,bad,time.monotonic()-start),flush=True)
        return 0 if count else 2
if __name__=='__main__':
    try: sys.exit(main())
    except KeyboardInterrupt: print('Stopped'); sys.exit(130)
    except (OSError,ValueError,KeyError) as e: print('ERROR:',e,file=sys.stderr); sys.exit(1)
