#!/usr/bin/python3
import argparse, socket, base64, os, hashlib, json, struct, threading, time, math, sys, signal, fcntl

URL_HOST='127.0.0.1'; PORT=8088
latest=(None,0.0)

def receive():
    global latest
    while True:
        try:
            with socket.create_connection((URL_HOST,PORT),timeout=3) as s:
                key=base64.b64encode(os.urandom(16)).decode()
                s.sendall((f'GET /ws HTTP/1.1\r\nHost: {URL_HOST}:{PORT}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\nOrigin: http://127.0.0.1:8088\r\n\r\n').encode())
                with s.makefile('rb') as f:
                    status=f.readline(8192); headers={}
                    if not status.startswith(b'HTTP/1.1 101 '): raise ValueError('upgrade failed')
                    for _ in range(64):
                        line=f.readline(8192)
                        if line==b'\r\n': break
                        k,v=line.decode().split(':',1); headers[k.lower()]=v.strip()
                    else: raise ValueError('headers')
                    expected=base64.b64encode(hashlib.sha1((key+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').encode()).digest()).decode()
                    if headers.get('sec-websocket-accept')!=expected: raise ValueError('handshake')
                    while True:
                        h=f.read(2)
                        if len(h)!=2: raise EOFError()
                        op=h[0]&15; n=h[1]&127
                        if h[1]&128 or not h[0]&128: raise ValueError('frame')
                        if n==126: n=struct.unpack('!H',f.read(2))[0]
                        elif n==127: n=struct.unpack('!Q',f.read(8))[0]
                        if n>65535: raise ValueError('frame size')
                        p=f.read(n)
                        if len(p)!=n or op==8: raise EOFError()
                        if op==1:
                            data=json.loads(p)
                            if isinstance(data,dict): latest=(data,time.monotonic())
        except (OSError,ValueError,EOFError,struct.error): pass
        latest=(None,0.0); time.sleep(1)

COLORS=['#30343b','#ff3939','#22e56b','#ffb800','#368aff','#ff36aa','#00d9ff','#eeeeee']
def scale(db): return max(0,min(1,(db+72)/72))
def response(b,hz,low):
    # RBJ biquad approximation at 48 kHz; shelf slope fixed to 1.
    A=10**(b['G']/40); w=2*math.pi*min(b['F'],23999)/48000; c=math.cos(w); sn=math.sin(w); a=sn/(2*b['Q'])
    if b['Type']=='SHV':
        k=math.sqrt(2*A)*sn
        if low: B=(A*((A+1)-(A-1)*c+k),2*A*((A-1)-(A+1)*c),A*((A+1)-(A-1)*c-k)); D=((A+1)+(A-1)*c+k,-2*((A-1)+(A+1)*c),(A+1)+(A-1)*c-k)
        else: B=(A*((A+1)+(A-1)*c+k),-2*A*((A-1)+(A+1)*c),A*((A+1)+(A-1)*c-k)); D=((A+1)-(A-1)*c+k,2*((A-1)-(A+1)*c),(A+1)-(A-1)*c-k)
    else: B=(1+a*A,-2*c,1-a*A); D=(1+a/A,-2*c,1-a/A)
    z=complex(math.cos(2*math.pi*hz/48000),-math.sin(2*math.pi*hz/48000)); return 20*math.log10(max(1e-12,abs((B[0]+B[1]*z+B[2]*z*z)/(D[0]+D[1]*z+D[2]*z*z))))
class Silence:
    def __init__(self): self.reset()
    def reset(self): self.quiet=True; self.since=None
    def update(self,db,now):
        if self.quiet:
            if db>=-85: self.quiet=False; self.since=None
        elif db<=-90:
            if self.since is None: self.since=now
            if now-self.since>=0.2: self.quiet=True
        else: self.since=None
        return self.quiet

class View:
    def __init__(self, Gtk, Gdk, GLib, args):
        self.Gtk=Gtk; self.Gdk=Gdk; self.GLib=GLib; self.args=args
        self.full=False; self.peaks=[-72]*17; self.paths=[None]*17
        self.silence=[Silence() for _ in range(17)]
        self.root=Gtk.Window(title='WING Satellite')
        self.root.set_default_size(1280,800)
        self.root.connect('destroy',lambda *_: Gtk.main_quit())
        self.root.connect('key-press-event',self.key)
        self.root.connect('window-state-event',self.state)
        self.area=Gtk.DrawingArea(); self.root.add(self.area)
        self.area.connect('draw',self.draw)
        self.root.maximize(); self.root.show_all()
        display=Gdk.Display.get_default()
        self.log(f"backend={display.__gtype__.name} display={display.get_name()} session={os.environ.get('XDG_SESSION_TYPE')} wayland={os.environ.get('WAYLAND_DISPLAY')}")
        if not args.windowed: GLib.timeout_add(500,self.start_fullscreen)
        GLib.timeout_add(34,self.tick)
    def log(self,message):
        if self.args.debug_window: print(f"WINDOW {time.monotonic():.3f} {message}",flush=True)
    def start_fullscreen(self):
        self.request_fullscreen(True); return False
    def request_fullscreen(self,target):
        self.log(f"request fullscreen={target} confirmed={self.full}")
        if target: self.root.fullscreen()
        else: self.root.unfullscreen()
        self.GLib.timeout_add(1000,self.report_state)
    def report_state(self):
        window=self.root.get_window()
        if window is not None: self.log(f"state after request: {window.get_state()}")
        return False
    def state(self,widget,event):
        self.full=bool(event.new_window_state & self.Gdk.WindowState.FULLSCREEN)
        self.log(f"state changed={event.changed_mask} new={event.new_window_state} fullscreen={self.full}")
        return False
    def key(self,widget,event):
        self.log(f"key={self.Gdk.keyval_name(event.keyval)} code={event.hardware_keycode} modifiers={event.state}")
        if event.keyval==self.Gdk.KEY_Escape: self.root.destroy(); return True
        if event.keyval==self.Gdk.KEY_F11 or (event.keyval in (self.Gdk.KEY_f,self.Gdk.KEY_F) and event.state & self.Gdk.ModifierType.CONTROL_MASK):
            self.request_fullscreen(not self.full)
            return True
        return False
    def tick(self):
        self.area.queue_draw(); return True
    def color(self,c):
        self.cr.set_source_rgb(*(int(c[i:i+2],16)/255 for i in (1,3,5)))
    def rect(self,x,y,w,h,c):
        self.color(c); self.cr.rectangle(x,y,w,h); self.cr.fill()
    def text(self,t,x,y,size=24,color='#dce4ec',anchor='center'):
        self.color(color); self.cr.select_font_face('DejaVu Sans'); self.cr.set_font_size(size)
        xb,yb,w,h,_,_=self.cr.text_extents(t)
        self.cr.move_to(x-xb-(0 if anchor=='w' else w if anchor=='e' else w/2),y-yb-h/2); self.cr.show_text(t)
    def draw_eq(self,f,channels):
        e=f.get('EQ') or {}; selected=f.get('Selected'); ch=next((a for a in channels if a.get('Path')==selected),{})
        self.text('EQ · '+str(ch.get('Name',selected or '—')),960,130,36)
        x,y,w,h=140,200,1640,690
        self.rect(x,y,w,h,'#171e27')
        def fx(hz): return x+w*math.log10(hz/20)/3
        def fy(db): return y+h*(18-max(-18,min(18,db)))/36
        for hz in (20,50,100,200,500,1000,2000,5000,10000,20000):
            xx=fx(hz); self.rect(xx,y,1,h,'#35414e'); self.text(str(hz),xx,y+h+22,18)
        for db in range(-18,19,6):
            yy=fy(db); self.rect(x,yy,w,2 if db==0 else 1,'#637080' if db==0 else '#35414e'); self.text(str(db),x-15,yy,20,anchor='e')
        r=f.get('RTA') or {}; raw=r.get('Raw') or []
        if len(raw)==120:
            self.color('#27576b'); self.cr.move_to(x,y+h)
            for i,v in enumerate(raw):
                xx=x+w*i/119; yy=y+h*(1-max(0,min(1,(v/256+72)/72)))
                self.cr.line_to(xx,yy)
            self.cr.line_to(x+w,y+h); self.cr.close_path(); self.cr.fill()
            src=('CH '+str(r['Source']+1) if r['Source']<40 else 'Index '+str(r['Source'])) if r.get('SourceKnown') else 'unbekannt'
            self.text('RTA: '+src+' / '+str(r.get('Tap') or '?')+' · Skala vorläufig',x+12,y+25,20,'#a5d8ed',anchor='w')
        else: self.text('RTA: keine Daten',x+12,y+25,20,'#a5d8ed',anchor='w')
        bands=e.get('Bands') or []
        if e.get('Ready') and len(bands)==6:
            self.text('EQ ACTIVE' if e.get('Enabled') else 'EQ BYPASS',960,175,24,'#00df60' if e.get('Enabled') else '#ffb800')
            if e.get('Enabled'):
                self.color('#00d9ff'); self.cr.set_line_width(4)
                for i in range(401):
                    hz=20*10**(3*i/400); db=sum(response(b,hz,j==0) for j,b in enumerate(bands)); xx=fx(hz); yy=fy(db)
                    (self.cr.move_to if i==0 else self.cr.line_to)(xx,yy)
                self.cr.stroke()
            else: self.rect(x,fy(0),w,3,'#ffb800')
            for i,b in enumerate(bands):
                self.text(f"{['LOW','MID 1','MID 2','MID 3','MID 4','HIGH'][i]}  {b['F']:.0f} Hz  {b['G']:+.1f} dB  Q {b['Q']:.2f}",350+(i%3)*610,955+(i//3)*40,23)
        else: self.text('EQ-Daten fehlen / Modell nicht unterstützt',960,545,32,'#ffb800')
        for i,a in enumerate(channels[:17]):
            xx=80+i*104; db=a.get('DB'); self.rect(xx,1050,92,70,'#242b35')
            if isinstance(db,(int,float)) and math.isfinite(db) and db>-90: self.rect(xx,1050,92*scale(db),70,'#00df60')
            self.text(str(a.get('Name') or '—')[:7],xx+46,1085,18)
        self.text('EQ · MODELLIERTER FREQUENZGANG',1880,1170,22,anchor='e')
    def draw_comp(self, frame):
        comp = frame.get('Comp') or {}
        channel = comp.get('Channel') or '—'
        self.text(f'COMPRESSOR · {channel}', 960, 137, 36)
        if not comp.get('Model') or comp['Model'] != 'COMP':
            message = (f"Unsupported model: {comp['Model']}" if comp.get('Model')
                       else 'Waiting for compressor data' if frame.get('Selected') else 'Select a channel')
            self.text(message, 960, 550, 32, '#ffb800')
            return

        x, y, w, h = 145, 245, 980, 740
        low, high = comp['Min'], comp['Max']

        def fx(db):
            return x + w * (db - low) / (high - low)

        def fy(db):
            return y + h * (high - db) / (high - low)

        self.rect(x, y, w, h, '#171e27')
        for db in range(low, high + 1, 12):
            xx, yy = fx(db), fy(db)
            self.rect(xx, y, 1, h, '#35414e')
            self.rect(x, yy, w, 1, '#35414e')
            self.text(str(db), xx, y + h + 24, 21)
            self.text(str(db), x - 16, yy, 21, anchor='e')
        self.text('INPUT (dB)', x + w / 2, 1055, 24)
        self.text('OUTPUT (dB)', x, 205, 24, anchor='w')

        self.cr.save()
        self.cr.rectangle(x, y, w, h)
        self.cr.clip()
        self.color('#637080')
        self.cr.set_line_width(2)
        self.cr.set_dash([10, 8])
        self.cr.move_to(fx(low), fy(low))
        self.cr.line_to(fx(high), fy(high))
        self.cr.stroke()
        if comp.get('Ready') and comp.get('Enabled'):
            xx = fx(comp['Threshold'])
            self.color('#ffb800')
            self.cr.move_to(xx, y)
            self.cr.line_to(xx, y + h)
            self.cr.stroke()
        self.cr.set_dash([])
        curve = comp.get('Curve') or []
        if curve:
            self.color('#00d9ff' if comp['Enabled'] else '#aeb8c5')
            self.cr.set_line_width(4)
            self.cr.move_to(fx(low), fy(curve[0]))
            for i, output in enumerate(curve[1:], 1):
                self.cr.line_to(fx(low + i), fy(output))
            self.cr.stroke()
        self.cr.restore()

        status = ('ACTIVE' if comp['Enabled'] else 'BYPASS') if comp['Ready'] else 'WAITING FOR DATA'
        self.text(status, 1220, 205, 24, '#4ade80' if comp['Ready'] and comp['Enabled'] else '#ffb800', 'w')
        for i, setting in enumerate(comp.get('Settings') or []):
            yy = 245 + i * 74
            self.rect(1190, yy, 600, 66, '#171e27')
            self.text(setting['Label'], 1220, yy + 33, 27, anchor='w')
            self.text(setting['Value'], 1758, yy + 33, 30, anchor='e')
        self.text('MODELLED TRANSFER CURVE', 1880, 1170, 22, anchor='e')

    def draw_playback(self, overlay):
        if not overlay:
            return
        sessions = overlay.get('Sessions') or []
        selected = overlay.get('Selected', -1)
        recorded = overlay.get('RecordedAt') or []
        self.cr.set_source_rgba(0, 0, 0, .68)
        self.cr.paint()
        self.rect(72, 127, 1776, 945, '#1a212a')
        self.text('SD RECORDINGS', 104, 173, 32, anchor='w')
        if not sessions:
            self.text(overlay.get('Status') or 'No recordings', 104, 230, anchor='w')
            return
        self.text(f'{len(sessions)} recordings', 1816, 173, 24, anchor='e')
        columns = (len(sessions) + 24) // 25
        width = 1712 / columns
        for index, name in enumerate(sessions):
            column, row = divmod(index, 25)
            x, y = 104 + column * width, 213 + row * 32
            if index == selected:
                self.rect(x, y, width - 8, 30, '#25445a')
            stamp = recorded[index] if index < len(recorded) else ''
            stamp_width = 0
            if stamp:
                self.text(stamp, x + width - 16, y + 15, 19, '#aeb8c5', 'e')
                stamp_width = self.cr.text_extents(stamp)[2] + 8
            self.cr.save()
            self.cr.rectangle(x, y, max(0, width - 16 - stamp_width), 30)
            self.cr.clip()
            self.text(f'{len(sessions) - index:02d}  {name}', x + 8, y + 15, 23, anchor='w')
            self.cr.restore()

    def draw_now_playing(self, playback):
        if not playback:
            return
        self.cr.save()
        self.cr.rectangle(40, 1135, 1350, 62)
        self.cr.clip()
        label = f"▶ {playback['Elapsed']} / {playback['Duration']}   {playback['Name']}"
        stamp = playback.get('RecordedAt')
        self.text(label, 40, 1158 if stamp else 1170, 32, '#4ade80', 'w')
        if stamp:
            self.text(stamp, 40, 1186, 19, '#aeb8c5', 'w')
        self.cr.restore()

    def draw(self,widget,cr):
        self.cr=cr; cr.save(); cr.scale(widget.get_allocated_width()/1920,widget.get_allocated_height()/1200)
        self.rect(0,0,1920,1200,'#101318')
        f,t=latest; f=f or {}; now=time.monotonic(); online=bool(f.get('Online') and now-t<1); channels=f.get('Channels') or []
        self.text('WING SATELLITE', 40, 50, 32, anchor='w')
        self.text('● CONNECTED' if online else '● OFFLINE', 960, 50, 26, '#4ade80' if online else '#f87171')
        mode_label = str(f.get('Mode', 'WAITING')).upper()
        send_bus = f.get('SendBus') if online else None
        if send_bus:
            mode_label = f"BUS {send_bus['Number']}"
            if send_bus.get('Name'):
                mode_label += f" · {send_bus['Name']}"
        self.text(f"F{f.get('Layer', '–')} · {mode_label}", 1880, 50, 28, anchor='e')
        self.rect(40, 85, 1840, 2, '#303943')
        mode = f.get('Mode', '')
        if online and (str(mode).startswith('eq') or mode in ('dyn', 'dyn2')):
            if mode in ('dyn', 'dyn2'):
                self.draw_comp(f)
            else:
                self.draw_eq(f,channels)
            self.draw_now_playing(f.get('NowPlaying'))
            self.draw_playback(f.get('Playback'))
            cr.restore(); return False
        self.text('EXTENDER',485,125); self.text('X-TOUCH',1320,125)
        for d in [0,-6,-12,-18,-24,-36,-48,-60,-72]: self.text(str(d),65,970-800*scale(d),20,anchor='e')
        for i in range(17):
            x=80+i*104+(12 if i>=8 else 0)+(10 if i==16 else 0)
            a=channels[i] if i<len(channels) else {}; db=a.get('DB') if online else None
            if not isinstance(db,(int,float)) or not math.isfinite(db): db=None
            if self.paths[i]!=a.get('Path') or db is None:
                self.peaks[i]=-72; self.paths[i]=a.get('Path'); self.silence[i].reset()
            quiet=db is not None and self.silence[i].update(db,now)
            if quiet: db=-100; self.peaks[i]=-72
            if db is not None: self.peaks[i]=max(db,self.peaks[i]-.4)
            self.rect(x,150,96,945,'#25445a' if a.get('Selected') and online else '#1a212a')
            for j in range(48):
                d=-72+j*1.5
                self.rect(x+25,970-(j+1)*800/48,46,800/48-3,('#ff3434' if d>=-3 else '#ffd000' if d>=-18 else '#00df60') if db is not None and db>=d else '#29333e')
            if db is not None and not quiet and self.peaks[i]>-72: self.rect(x+22,970-800*scale(self.peaks[i]),52,3,'#e5e7eb')
            self.text('—' if db is None else '−∞' if db<=-100 else f'{db:.1f}',x+48,1005)
            color=a.get('Color',7); self.rect(x+3,1020,90,39,COLORS[color] if isinstance(color,int) and 0<=color<8 else COLORS[7]); self.text(str(a.get('Name') or '—')[:7],x+48,1040,18,'#101216' if color in (2,3,6,7) else '#ffffff')
            strip_label = str(i + 1)
            if i == 16:
                strip_label = f"BUS {send_bus['Number']}" if send_bus else 'MAIN'
            self.text(strip_label, x + 48, 1085, 19)
            if online and a.get('Mute'): self.text('M',x+12,180,19,'#f87171')
            if online and a.get('Solo'): self.text('S',x+76,180,19,'#fde047')
        self.rect(40,1120,1840,2,'#303943'); self.text('● REC '+str(f.get('Elapsed','')) if online and f.get('Recording')=='REC' else '',40,1170,32,'#f87171','w'); self.text('PASSIVE · METERING',1880,1170,24,anchor='e')
        if online:
            self.draw_now_playing(f.get('NowPlaying'))
            self.draw_playback(f.get('Playback'))
        cr.restore(); return False

if __name__=='__main__':
    parser=argparse.ArgumentParser(description='WING Satellite 0.12.3')
    parser.add_argument('--stop',action='store_true')
    group=parser.add_mutually_exclusive_group()
    group.add_argument('--fullscreen',action='store_true')
    group.add_argument('--windowed',action='store_true')
    parser.add_argument('--debug-window',action='store_true')
    args=parser.parse_args()
    if args.stop and (args.fullscreen or args.windowed or args.debug_window): parser.error('--stop must be used alone')
    # Per-user lock: stop only the running satellite, never the bridge.
    path=os.path.join(os.environ.get('XDG_RUNTIME_DIR',f'/tmp/wing-satellite-{os.getuid()}'),'wing-satellite.pid')
    os.makedirs(os.path.dirname(path),mode=0o700,exist_ok=True)
    with open(path,'a+') as lock:
        try: fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        except BlockingIOError:
            if args.stop:
                lock.seek(0); pid=int(lock.read().strip()); os.kill(pid,signal.SIGTERM)
            else: print('Satellite läuft bereits. --stop beendet ihn.')
            sys.exit(0)
        if args.stop:
            print('Satellite läuft nicht.'); sys.exit(0)
        lock.seek(0); lock.truncate(); lock.write(str(os.getpid())); lock.flush()
        import gi
        gi.require_version('Gtk','3.0')
        from gi.repository import Gtk, Gdk, GLib
        view=View(Gtk,Gdk,GLib,args)
        def terminate():
            view.root.destroy(); return False
        GLib.unix_signal_add(GLib.PRIORITY_DEFAULT,signal.SIGTERM,terminate)
        threading.Thread(target=receive,daemon=True).start()
        Gtk.main()
