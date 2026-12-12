#!/usr/bin/env python3
import argparse,json,socket,struct,time,secrets,signal,sys

def pad(s):
 b=s.encode()+b'\0'; return b+b'\0'*((-len(b))%4)
def string(b,o):
 e=b.index(0,o); return b[o:e].decode(),(e+4)&~3
def parse(b):
 p,o=string(b,0); tags,o=string(b,o); vals=[]
 for t in tags[1:]:
  if t=='s': v,o=string(b,o)
  elif t in 'if': v=struct.unpack_from('>'+t,b,o)[0]; o+=4
  else: raise ValueError('unsupported OSC type '+t)
  vals.append(v)
 return p,vals

def frame(b): return b'\xdf\xd3'+b.replace(b'\xdf',b'\xdf\xdf')+b'\xdf\xd1'
def log(**kw): print(json.dumps(kw),flush=True)
BASE='/cfg/rta/'
def confirmed(actual,src):
 return actual['rtasrc']==src

def main():
 p=argparse.ArgumentParser(); p.add_argument('--wing'); p.add_argument('--bass',type=int); p.add_argument('--empty',type=int); p.add_argument('--self-test',action='store_true'); a=p.parse_args()
 if a.self_test:
  assert parse(pad(BASE+'rtasrc')+pad(',sfi')+pad('9')+struct.pack('>fi',.1,9))[1][-1]==9
  assert parse(pad(BASE+'rtatap')+pad(',s')+pad('PREEQ'))[1]==['PREEQ']; assert confirmed({'rtasrc':8,'$src':7,'rtatap':'PREEQ','$tap':'PREEQ'},8)
  assert confirmed({'rtasrc':8,'$src':8,'rtatap':'IN','$tap':'IN'},8)
  assert not confirmed({'rtasrc':7},8)
  print('PASS'); return
 if a.bass is None: a.bass=int(input('Bass Input-Kanal (1–40): '))
 if a.empty is None: a.empty=int(input('Unbelegter Input-Kanal (1–40): '))
 if not 1<=a.bass<=40 or not 1<=a.empty<=40 or a.bass==a.empty: p.error('Zwei verschiedene Input-Kanaele 1–40 erforderlich')
 host=a.wing or json.load(open('/etc/wing-bridge/config.json'))['Wing'].rsplit(':',1)[0]
 ip=socket.gethostbyname(host)
 with socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as osc, socket.socket(socket.AF_INET,socket.SOCK_DGRAM) as u, socket.create_connection((ip,2222),timeout=3) as c:
  osc.connect((ip,2223)); osc.settimeout(.3); u.bind(('',0)); u.settimeout(.2)
  def get(k):
   path=BASE+k
   for _ in range(3):
    osc.send(pad(path)+pad(',')); end=time.monotonic()+.5
    while time.monotonic()<end:
     try: addr,v=parse(osc.recv(8192))
     except (socket.timeout,ValueError,struct.error): continue
     if addr==path and v: return v[-1] if k in ('rtasrc','$src','rtaauto') else v[0] if isinstance(v[0],str) and k in ('rtatap','$tap','rtadecay','rtadet') else v[-1]
   raise RuntimeError('No OSC reply: '+path)
  def setv(k,v):
   msg=pad(BASE+k)+(pad(',i')+struct.pack('>i',v) if isinstance(v,int) else pad(',s')+pad(v)); osc.send(msg)
  keys=['rtasrc']; old={k:get(k) for k in ['rtasrc','rtatap']}; log(event='original',**old)
  if not isinstance(old['rtasrc'],int) or not isinstance(old['rtatap'],str): raise RuntimeError('Unexpected OSC value types')
  for k in ['$src','$tap','rtadecay','rtadet','rtarange','rtagain','rtaauto']: log(event='config',key=k,value=get(k))
  report=secrets.token_bytes(4); req=frame(b'\xd4'+report+b'\xdc\xaa\xde'); c.sendall(frame(b'\xd3'+struct.pack('>H',u.getsockname()[1])))
  changed={}; start=time.monotonic()
  try:
   for label,src in [('BASS_A',a.bass),('EMPTY',a.empty),('BASS_B',a.bass)]:
    for k,v in [('rtasrc',src)]:
     if get(k)!=changed.get(k,old[k]): raise RuntimeError('External RTA change: '+k)
     changed[k]=v; setv(k,v)
    deadline=time.monotonic()+3
    while True:
     time.sleep(.25); actual={k:get(k) for k in ['rtasrc','rtatap','$src','$tap']}
     if confirmed(actual,src) or time.monotonic()>=deadline: break
    log(event='phase',phase=label,requested=src,expected_effective=src-1,actual=actual)
    if not confirmed(actual,src): raise RuntimeError('Configured source not confirmed')
    if actual['$src']!=src-1 or actual['$tap']!=actual['rtatap']: log(event='effective_warning',phase=label,actual=actual)
    end=time.monotonic()+15; renew=0; n=0
    while time.monotonic()<end:
     now=time.monotonic()
     if now>=renew: c.sendall(req); renew=now+2
     try: b,peer=u.recvfrom(4096)
     except socket.timeout: continue
     if peer[0]!=ip or len(b)!=244 or b[:4]!=report: continue
     vals=struct.unpack('>120h',b[4:]); n+=1; log(t=round(time.monotonic()-start,3),phase=label,peak_raw=max(vals),peak_bin=vals.index(max(vals)),raw=vals)
    log(event='phase_end',phase=label,frames=n,source=get('$src'),tap=get('$tap'))
  finally:
   for k in reversed(keys):
    if k not in changed: continue
    try:
     if get(k)==changed[k]:
      setv(k,old[k]); time.sleep(.15); log(event='restore',key=k,expected=old[k],actual=get(k))
     else: log(event='restore_skipped',key=k,reason='current value differs from tester value')
    except Exception as e: log(event='restore_failed',key=k,error=str(e),original=old[k])
if __name__=='__main__':
 def stop(*_): raise KeyboardInterrupt
 signal.signal(signal.SIGTERM,stop)
 try: main()
 except KeyboardInterrupt: log(event='interrupted'); sys.exit(130)
 except Exception as e: log(event='error',error=str(e)); sys.exit(1)
