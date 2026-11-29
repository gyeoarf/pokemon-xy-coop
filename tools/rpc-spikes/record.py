#!/usr/bin/env python3
"""Enregistre la trajectoire du joueur dans un fichier JSON Lines.
usage: record.py sortie.jsonl [duree_s] [--script "tokens drv"]"""
import sys, json, time, threading
from xy import *

def sample(c, s, a):
    d = c.read_memory(s, 0x120); e = c.read_memory(a + 0x40, 0x130)
    zone, dr = struct.unpack('<HH', c.read_memory(SAVE_SIT, 4))
    return dict(zone=zone, dir=dr,
                pos=struct.unpack('<3f', d[0xEC:0xF8]), tile=struct.unpack('<3f', d[0x94:0xA0]),
                dvec=struct.unpack('<3f', d[0x1c:0x28]),
                rot=struct.unpack('<3f', e[0x120:0x12c]), state=e[0x0e], anim=e[0x0c:0x10].hex())

def record(c, path, dur, hz=120):
    k, s, a = player_slot(c)
    t0 = time.time(); last = None; n = 0
    with open(path, 'w') as f:
        while time.time() - t0 < dur:
            t = time.time() - t0
            try:
                if u32(c, s + 0x97c) != a or u32(c, a) != ACTOR_VT:
                    k, s, a = player_slot(c)   # la table change avec la carte
                smp = sample(c, s, a)
            except Exception as ex:
                time.sleep(0.05); continue
            key = json.dumps(smp)
            if key != last:
                smp['t'] = round(t, 4); f.write(json.dumps(smp) + '\n'); last = key; n += 1
            time.sleep(max(0, 1 / hz - (time.time() - t0 - t)))
    return n

if __name__ == '__main__':
    out = sys.argv[1]; dur = float(sys.argv[2]) if len(sys.argv) > 2 else 30
    c = connect()
    if '--script' in sys.argv:
        seq = sys.argv[sys.argv.index('--script') + 1]
        c2 = connect()
        threading.Thread(target=lambda: run(c2, seq), daemon=True).start()
    print(record(c, out, dur), 'echantillons ->', out)
