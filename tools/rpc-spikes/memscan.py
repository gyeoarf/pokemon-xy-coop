"""Outils de recherche mémoire par diff (façon Cheat Engine) via le RPC d'Azahar."""
import struct, time, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from drv import connect, run, shot
try:
    import numpy as np
except ImportError:
    np = None

def probe(c, lo, hi, step=0x100000):
    """Renvoie les plages lisibles [(debut, fin)] en testant par pas."""
    out = []; cur = None
    a = lo
    while a < hi:
        try:
            d = c.read_memory(a, 16)
        except Exception:
            d = None
        ok = bool(d) and len(d) == 16
        if ok and cur is None: cur = a
        if not ok and cur is not None: out.append((cur, a)); cur = None
        a += step
    if cur is not None: out.append((cur, hi))
    return out

def snap(c, regions):
    return {lo: c.read_memory(lo, hi - lo) for lo, hi in regions}

HEAP = (0x08000000, 0x0E000000)

def heap(c, lo=HEAP[0], hi=HEAP[1]):
    return np.frombuffer(c.read_memory(lo, hi - lo), dtype=np.uint8)
