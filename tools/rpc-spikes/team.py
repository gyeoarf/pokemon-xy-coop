#!/usr/bin/env python3
"""Affiche l'équipe du joueur (X/Y 1.0) lue dans la mémoire du jeu par le RPC d'Azahar.
Emplacement i : 0x08CE1CE8 + 484*i ; données chiffrées PK6 (232 octets) à +0, statistiques chiffrées (28 octets) à +0x158."""
import struct
from drv import connect
import pk6
PARTY=0x08CE1CE8; STRIDE=484
def team(c):
    out=[]
    for i in range(6):
        ek=c.read_memory(PARTY+STRIDE*i,232); p=pk6.decrypt(ek)
        if not p: continue
        sp,=struct.unpack_from('<H',p,8)
        if sp==0: continue
        ec,=struct.unpack_from('<I',ek,0)
        st=pk6.crypt(c.read_memory(PARTY+STRIDE*i+0x158,28),ec)
        d=pk6.parse(p); d.update(slot=i,status=struct.unpack_from('<I',st,0)[0],level=st[4],hp=struct.unpack_from('<H',st,8)[0],hpmax=struct.unpack_from('<H',st,10)[0])
        out.append(d)
    return out
if __name__=='__main__':
    for m in team(connect()): print(m)
