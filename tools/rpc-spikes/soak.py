"""Essai long à deux jeux : marches aléatoires, menus, B réguliers ; journalise zone, images/s et gels."""
import sys, time, random, threading, struct
sys.path.insert(0, __import__('os').path.dirname(__file__))  # azahar_rpc.py est à côté
from azahar_rpc import AzaharRPC
def conn(port):
    c=AzaharRPC(port=port,timeout=3); c.set_process(11); return c
def st(c):
    d=c.read_memory(0x8C67180,0x1C); z,dr=struct.unpack('<HH',d[:4]); x,y,zz=struct.unpack('<3f',d[0x10:0x1C]); return z,round(x),round(zz)
DUR=float(sys.argv[1]); stop=False
def player(port,seed):
    c=conn(port); r=random.Random(seed); t0=time.time(); nxt_menu=time.time()+r.uniform(40,80)
    while not stop:
        try:
            x,y=r.choice([(154,0),(-154,0),(0,154),(0,-154)]); b=('B',) if r.random()<0.4 else ()
            c.set_input(buttons=b,circle_pad=(x,y)); time.sleep(r.uniform(0.3,1.2)); c.set_input(); time.sleep(r.uniform(0.1,0.6))
            if r.random()<0.15: c.set_input(buttons=('B',)); time.sleep(0.12); c.set_input(); time.sleep(0.3)
            if time.time()>nxt_menu:
                nxt_menu=time.time()+r.uniform(40,80)
                c.set_input(buttons=('X',)); time.sleep(0.12); c.set_input(); time.sleep(3.0)
                for _ in range(2): c.set_input(buttons=('B',)); time.sleep(0.12); c.set_input(); time.sleep(0.8)
        except Exception as e:
            print(time.strftime('%H:%M:%S'),port,'ERREUR RPC',e,flush=True); time.sleep(2)
for p,s in ((45987,1),(45988,2)): threading.Thread(target=player,args=(p,s),daemon=True).start()
t0=time.time(); X=conn(45987); Y=conn(45988); frozen=0
while time.time()-t0<DUR:
    time.sleep(30)
    try:
        fx=X.perf_stats(reset=True)['game_fps']; fy=Y.perf_stats(reset=True)['game_fps']
        line='%s X %s %.0f i/s | Y %s %.0f i/s'%(time.strftime('%H:%M:%S'),st(X),fx,st(Y),fy)
        if fx<5 or fy<5: frozen+=1; line+='  <-- GEL ?'
        print(line,flush=True)
    except Exception as e: print(time.strftime('%H:%M:%S'),'ERREUR',e,flush=True)
stop=True; time.sleep(2); print('fin, alertes de gel:',frozen,flush=True)
