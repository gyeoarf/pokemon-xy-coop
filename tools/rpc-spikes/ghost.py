#!/usr/bin/env python3
"""Spike 3 : fait rejouer une trajectoire enregistrée à un PNJ de la carte (fantôme).
usage: ghost.py traj.jsonl [--slot N] [--loop K] [--dx cases] [--dz cases] [--shots prefixe:n]"""
import sys, os, json, time, bisect
sys.path.insert(0, os.path.expanduser('..'))
from xy import *
from drv import shot

def load(path):
    return [json.loads(l) for l in open(path)]

def interp(tr, ts, t):
    i = bisect.bisect_right(ts, t) - 1
    i = max(0, min(i, len(tr) - 1)); a = tr[i]
    if i + 1 < len(tr):
        b = tr[i + 1]; dt = b['t'] - a['t']
        if 0 < dt < 0.25 and a['zone'] == b['zone']:
            w = (t - a['t']) / dt
            pos = [x + (y - x) * w for x, y in zip(a['pos'], b['pos'])]
            return a, pos
    return a, a['pos']

def write_ghost(c, s, pos, dvec, extra=True):
    tile = ((pos[0] - 9) / 18, 8.0, (pos[2] - 9) / 18)
    tb = struct.pack('<3f', round(tile[0]), tile[1], round(tile[2]))
    pb = struct.pack('<3f', *pos)
    c.write_memory(s + 0xEC, pb); c.write_memory(s + 0x114, pb)
    if extra:
        # garde la case d'origine en Y (hauteur de case lue sur place)
        for off in (0x68, 0x94, 0xC0):
            c.write_memory(s + off, tb[:4]); c.write_memory(s + off + 8, tb[8:])
        c.write_memory(s + 0x1c, struct.pack('<3f', *dvec) * 4)

def main():
    a = sys.argv[1:]
    def opt(n, d):
        return type(d)(a[a.index(n) + 1]) if n in a else d
    tr = load(a[0]); ts = [x['t'] for x in tr]
    c = connect()
    slot_i = opt('--slot', -1); loops = opt('--loop', 1); dx = opt('--dx', 0.0); dz = opt('--dz', 0.0)
    shots = opt('--shots', '')
    pk, ps, pa = player_slot(c)
    cand = [x for x in slots(c) if x[0] != pk]
    k, s, act = [x for x in cand if x[0] == slot_i][0] if slot_i >= 0 else cand[0]
    print('fantome = slot', k, hex(s), 'acteur', hex(act))
    zone0 = struct.unpack('<H', c.read_memory(SAVE_SIT, 2))[0]
    dur = ts[-1]; t0 = time.time(); n = 0; nshot = 0
    sp, sn = (shots.split(':') + ['0'])[:2] if shots else ('', '0'); sn = int(sn)
    while True:
        t = time.time() - t0
        if t > dur * loops: break
        # sécurité : la carte a changé ou le slot a été réattribué -> on arrête d'écrire
        zone = struct.unpack('<H', c.read_memory(SAVE_SIT, 2))[0]
        if zone != zone0 or u32(c, s + 0x97c) != act or (n % 20 == 0 and (u32(c, s) != MOVE_VT or u32(c, act) != ACTOR_VT)):
            print('carte changee ou slot reattribue a t=%.1f -> arret des ecritures' % t); break
        smp, pos = interp(tr, ts, t % dur)
        if smp['zone'] != zone:
            pos = [pos[0], pos[1] - 2000, pos[2]]   # autre carte : fantôme caché sous le sol
        else:
            pos = [pos[0] + 18 * dx, pos[1], pos[2] + 18 * dz]
        write_ghost(c, s, pos, smp['dvec'])
        n += 1
        if sn and t > (nshot + 0.5) * dur * loops / sn:
            print(shot(c, '%s%d.png' % (sp, nshot))); nshot += 1
        time.sleep(0.002)
    print('ecritures:', n, 'en', round(time.time() - t0, 1), 's')

if __name__ == '__main__':
    main()
