#!/bin/sh
set -eu
cd "$(dirname "$0")"
install -m755 wing-satellite.sh /usr/local/bin/wing-satellite
python3 - <<'PY'
import json,os,shutil,tempfile
p='/etc/wing-bridge/config.json'; s=os.stat(p); d=json.load(open(p)); shutil.copy2(p,p+'.pre-satellite');d['EnableSatellite']=True
fd,t=tempfile.mkstemp(dir=os.path.dirname(p));
with os.fdopen(fd,'w') as f: json.dump(d,f,indent=2);f.write('\n')
os.chmod(t,s.st_mode & 0o777);os.chown(t,s.st_uid,s.st_gid);os.replace(t,p)
PY
echo 'Satellite aktiviert. Bridge neu starten; im Desktop-Terminal wing-satellite ausführen.'
