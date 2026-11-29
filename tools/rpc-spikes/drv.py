#!/usr/bin/env python3
"""Pilote Azahar par RPC : séquences de touches + capture.
usage: drv.py "A A:0.5 down wait:2 A" [--shot nom.png]
  token = BOUTON[:pause_apres]  |  wait:secondes | hold:BOUTON:secondes | cp:x,y:secondes | touch:x,y
"""
import sys, time, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from azahar_rpc import AzaharRPC, BUTTONS
SHOTS = os.path.expanduser('~/pokexy-coop/run/shots')
os.makedirs(SHOTS, exist_ok=True)

def connect():
    c = AzaharRPC(port=int(os.environ.get('PORT', '45987')), timeout=2)
    if c.get_process() in (None, 0xFFFFFFFF):
        pl = c.process_list()
        pid = [p for p, (tid, name) in pl.items() if name.startswith('kujira')][0]
        c.set_process(pid)
    return c

def run(c, seq, speed=1.0):
    for tok in seq.split():
        p = tok.split(':')
        k = p[0]
        if k == 'wait':
            time.sleep(float(p[1]) / speed)
        elif k == 'hold':
            c.set_input(buttons=tuple(p[1].split('+'))); time.sleep(float(p[2]) / speed); c.set_input(); time.sleep(0.1)
        elif k == 'cp':
            x, y = map(int, p[1].split(','))
            btn = tuple(p[3].split('+')) if len(p) > 3 else ()
            c.set_input(buttons=btn, circle_pad=(x, y)); time.sleep(float(p[2]) / speed); c.set_input(); time.sleep(0.1)
        elif k == 'touch':
            x, y = map(int, p[1].split(','))
            c.set_input(touch=(x, y)); time.sleep(0.15); c.set_input(); time.sleep((float(p[2]) if len(p) > 2 else 0.4) / speed)
        else:
            c.set_input(buttons=(k,)); time.sleep(0.12); c.set_input()
            time.sleep((float(p[1]) if len(p) > 1 else 0.35) / speed)

def shot(c, name='shot.png'):
    path = os.path.join(SHOTS, name)
    with open(path, 'wb') as f:
        f.write(c.screenshot())
    return path

if __name__ == '__main__':
    c = connect()
    args = sys.argv[1:]
    name = 'shot.png'
    if '--shot' in args:
        i = args.index('--shot'); name = args[i + 1]; del args[i:i + 2]
    if args:
        run(c, args[0], float(os.environ.get('SPEED', '1')))
    print(shot(c, name))
