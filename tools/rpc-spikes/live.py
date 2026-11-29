#!/usr/bin/env python3
"""Affiche en direct zone, position, orientation et mode de déplacement du joueur (X/Y 1.0).
usage: uv run --with numpy python live.py [duree_s] [hz]"""
import sys, time, struct, math
def st(c):
    d=c.read_memory(0x8C67180,0x1C)
    zone,dr=struct.unpack('<HH',d[:4]); x,y,z=struct.unpack('<3f',d[0x10:0x1C])
    return zone,dr,round(x,1),round(y,1),round(z,1)
if __name__=='__main__':
    from xy import *
    dur=float(sys.argv[1]) if len(sys.argv)>1 else 30; hz=float(sys.argv[2]) if len(sys.argv)>2 else 30
    c=connect(); k,s,a=player_slot(c)
    MODE={2:'arret',4:'marche',5:'course'}; DIR='HBGD'
    t0=time.time(); n=0; bad=0; last=None
    while time.time()-t0<dur:
        t=time.time()
        try:
            if u32(c,s+0x97c)!=a or u32(c,a)!=ACTOR_VT: k,s,a=player_slot(c)
            zone,dr,x,y,z=st(c); yaw=struct.unpack('<f',c.read_memory(a+0x164,4))[0]; m=c.read_memory(a+0x4e,1)[0]
        except Exception as e:
            bad+=1; time.sleep(0.05); continue
        n+=1
        # contrôle de cohérence : pas de saut de plus de 2 cases entre deux lectures sur la même carte
        if last and last[0]==zone and (abs(x-last[1])>40 or abs(z-last[2])>40): bad+=1; print('\n! saut',last,(zone,x,z))
        last=(zone,x,z)
        sys.stdout.write('\rzone %3d  x %8.1f  y %6.1f  z %8.1f  dir %s  lacet %6.1f deg  %-7s ' % (zone,x,y,z,DIR[dr&3],math.degrees(yaw),MODE.get(m,'etat %d'%m))); sys.stdout.flush()
        time.sleep(max(0,1/hz-(time.time()-t)))
    print('\n%d lectures, %.1f Hz, %d anomalies' % (n,n/dur,bad))
