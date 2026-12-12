#!/bin/bash
set -euo pipefail
sudo python3 - <<'PY'
import json, os, shutil, tempfile, datetime
p='/etc/wing-bridge/config.json'
with open(p) as f: c=json.load(f)
print('Aktuelle MIDI-Pfade:', c.get('Extender'), c.get('XTouch'))
PY
amidi -l
read -r -p 'Extender-Pfad (z.B. /dev/snd/midiC4D0): ' ext
read -r -p 'X-Touch-Pfad (z.B. /dev/snd/midiC3D0): ' xt
[[ "$ext" != "$xt" && -c "$ext" && -c "$xt" ]] || { echo 'Ungueltige oder identische MIDI-Pfade'; exit 1; }
sudo python3 - "$ext" "$xt" <<'PY'
import json, os, shutil, tempfile, datetime, sys
p='/etc/wing-bridge/config.json'
with open(p) as f: c=json.load(f)
b=p+'.bak-'+datetime.datetime.now().strftime('%Y%m%d-%H%M%S')
shutil.copy2(p,b)
c.update(ManualMidiPaths=True, Extender=sys.argv[1], XTouch=sys.argv[2])
fd,tmp=tempfile.mkstemp(dir=os.path.dirname(p))
with os.fdopen(fd,'w') as f: json.dump(c,f,indent=2); f.write('\n')
st=os.stat(p); os.chmod(tmp,st.st_mode & 0o777); os.chown(tmp,st.st_uid,st.st_gid); os.replace(tmp,p)
print('Backup:',b)
PY
sudo systemctl restart wing-bridge
sudo systemctl status wing-bridge --no-pager
