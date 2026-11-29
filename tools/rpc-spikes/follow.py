#!/usr/bin/env python3
"""Spike 3, démo complète : le fantôme (PNJ 0 de Vaniville, modèle du héros) suit le joueur avec un retard,
disparaît quand le joueur change de carte et réapparaît au retour. C'est le prototype de l'étape 1 :
il suffit de remplacer la file locale par les positions reçues du réseau.
usage: follow.py duree_s [--delay 1.0] [--demo] [--shots prefixe:periode_s]"""
import sys, os, time, threading, collections, random
sys.path.insert(0, os.path.expanduser('..'))
from xy import *
from drv import shot, run
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from ghost import write_ghost

GHOST_ZONE = 0
SIG = b'\x00\x00\x70\x00\x2f\x00'      # entrée 0 de la table de zone de Vaniville (montagnard qui se promène)
HERO_MODEL = 2

def demo_player(stop):
    c = connect(); random.seed(3)
    def door():
        k, s, a = player_slot(c); teleport(c, s, 8415.0, 146.0, 10791.0); time.sleep(0.5)
    def inout():
        door(); run(c, "cp:0,154:1.8 wait:4 cp:0,-154:2.5 wait:4")
    inout()
    t0 = time.time()
    while time.time() - t0 < 45 and not stop.is_set():
        x, y = random.choice([(154, 0), (-154, 0), (0, 154), (0, -154)])
        b = ':B' if random.random() < 0.4 else ''
        run(c, "cp:%d,%d:%.2f%s wait:%.2f" % (x, y, random.uniform(0.4, 1.4), b, random.uniform(0.2, 1.2)))
    inout()
    run(c, "cp:0,-154:1.0 cp:154,0:1.0 wait:1.5 cp:-154,0:1.5:B wait:3")
    stop.set()

def main():
    a = sys.argv[1:]; dur = float(a[0])
    def opt(n, d): return type(d)(a[a.index(n) + 1]) if n in a else d
    delay = opt('--delay', 1.0); shots = opt('--shots', '')
    sp, per = (shots.split(':') + ['5'])[:2] if shots else ('', '0'); per = float(per)
    c = connect(); stop = threading.Event()
    if '--demo' in a: threading.Thread(target=demo_player, args=(stop,), daemon=True).start()
    q = collections.deque(); t0 = time.time(); nw = 0; npatch = 0; nshot = 0; active = False; events = []
    ps = pa = gs = ga = None
    while time.time() - t0 < dur and not stop.is_set():
        t = time.time() - t0
        try:
            if not active:
                # boucle serrée (~1 ms) tant que le fantôme n'est pas actif : la fenêtre est très courte
                for _ in range(40):
                    if c.read_memory(ZONE_NPC_TABLE, 6) == SIG: break
            zone = struct.unpack('<H', c.read_memory(SAVE_SIT, 2))[0]
            # 1) course au chargement : dès que la table de zone de Vaniville apparaît, on remplace le PNJ 0
            if c.read_memory(ZONE_NPC_TABLE, 6) == SIG:
                c.write_memory(ZONE_NPC_TABLE + 2, struct.pack('<HH', HERO_MODEL, 0)); npatch += 1
                events.append('%.1fs table de zone modifiee' % t)
            # 2) (re)trouver joueur et fantôme si besoin
            ok = ps is not None and u32(c, ps + 0x97c) == pa and u32(c, gs + 0x97c) == ga and zone == GHOST_ZONE
            if not ok:
                if active: events.append('%.1fs fantome desactive (zone %d)' % (t, zone)); active = False
                q.clear(); ps = None
                if zone == GHOST_ZONE:
                    sl = slots(c)
                    if sl and sl[0][0] == 0 and struct.unpack('<H', c.read_memory(sl[0][1] + 0x10, 2))[0] == HERO_MODEL:
                        pk, ps_, pa_ = player_slot(c)
                        if pk != 0 and f3(c, ps_ + 0xEC)[0] > 1000:
                            ps, pa = ps_, pa_; gs, ga = sl[0][1], sl[0][2]; active = True
                            events.append('%.1fs fantome actif (acteur %x)' % (t, ga))
            if active:
                d = c.read_memory(ps, 0x120)
                q.append((t, struct.unpack('<3f', d[0xEC:0xF8]), struct.unpack('<3f', d[0x1c:0x28])))
                while len(q) > 1 and q[1][0] <= t - delay: q.popleft()
                if q[0][0] <= t - delay or len(q) == 1:
                    write_ghost(c, gs, list(q[0][1]), q[0][2]); nw += 1
        except Exception as ex:
            events.append('%.1fs exception %r' % (t, ex)); ps = None; time.sleep(0.05)
        if per and t > (nshot + 1) * per:
            try: shot(c, '%s%d.png' % (sp, nshot))
            except Exception: pass
            nshot += 1
    print('\n'.join(events)); print('ecritures', nw, 'patchs', npatch, 'captures', nshot, 'duree %.1f' % (time.time() - t0))

if __name__ == '__main__':
    main()
