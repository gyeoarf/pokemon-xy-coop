"""Petits déplacements automatiques : marche dans une direction jusqu'à blocage ou changement de zone."""
import sys
from xy import *
from live import st
D={'U':(0,154),'D':(0,-154),'L':(-154,0),'R':(154,0)}
def walk(c,d,maxs=6,run_=True):
    z0=st(c)[0]; last=None; still=0; t0=time.time()
    c.set_input(circle_pad=D[d],buttons=('B',) if run_ else ())
    while time.time()-t0<maxs:
        time.sleep(0.15); s=st(c)
        if s[0]!=z0: break
        if last==s[2:]: still+=1
        else: still=0
        if still>=3: break
        last=s[2:]
    c.set_input(); time.sleep(0.3); return st(c)
if __name__=='__main__':
    c=connect()
    for tok in sys.argv[1].split():
        d=tok[0]; m=float(tok[1:]) if len(tok)>1 else 6
        print(tok, walk(c,d,m))
    print(shot(c,'nav.png'))
