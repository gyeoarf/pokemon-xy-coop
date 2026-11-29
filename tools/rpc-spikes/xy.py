"""Lecture de l'état du joueur X/Y 1.0 (adresses en cours de validation)."""
import struct
from ptrscan import *
SAVE_SIT=0x8C67180      # u16 zone, u16 dir, ..., +0x10 float x,y,z
POOL=0x8d03924; SLOT=0xaa8; NSLOT=19
MOVE_VT=0x5996a8
CH=(0x54381c,[0x10,0x54,0xa8])
def u32(c,a): return struct.unpack('<I',c.read_memory(a,4))[0]
def f3(c,a): return struct.unpack('<3f',c.read_memory(a,12))
def slots(c):
    out=[]
    for k in range(NSLOT):
        s=POOL+k*SLOT
        act=u32(c,s+0x97c)
        if HEAP[0]<=act<HEAP[1] and u32(c,act)==ACTOR_VT: out.append((k,s,act))
    return out
def player_slot(c):
    # le joueur est l'emplacement dont l'identifiant d'évènement (+0x0C) vaut 0xFF
    for k,s,act in slots(c):
        if struct.unpack('<H',c.read_memory(s+0x0c,2))[0]==0xFF: return k,s,act
    p=f3(c,SAVE_SIT+0x10)
    best=None
    for k,s,act in slots(c):
        q=f3(c,s+0xEC)
        d=sum(abs(a-b) for a,b in zip(p,q))
        if best is None or d<best[0]: best=(d,k,s,act)
    return best[1:]

def teleport(c, s, x, y, z, layer=None):
    # layer : valeur du milieu des triplets de case (niveau de collision). La laisser fausse bloque le joueur.
    if layer is not None:
        for off in (0x68, 0x94, 0xC0): c.write_memory(s + off + 4, struct.pack('<f', float(layer)))
    tb = struct.pack('<f', round((x - 9) / 18)); tz = struct.pack('<f', round((z - 9) / 18))
    for off in (0x68, 0x94, 0xC0):
        c.write_memory(s + off, tb); c.write_memory(s + off + 8, tz)
    for off in (0xEC, 0x114): c.write_memory(s + off, struct.pack('<3f', x, y, z))

ZONE_NPC_TABLE = 0x8d00650   # copie de travail des PNJ de la zone (entrées de 0x30 octets)
def patch_npc_on_load(c, orig6, new_model=2, new_move=None, timeout=8):
    """Course au chargement : dès que la table de zone contient l'entrée attendue, on la modifie
    avant que le jeu crée le personnage. orig6 = 6 premiers octets attendus de l'entrée 0."""
    t0 = time.time()
    while time.time() - t0 < timeout:
        if c.read_memory(ZONE_NPC_TABLE, 6) == orig6:
            c.write_memory(ZONE_NPC_TABLE + 2, struct.pack('<H', new_model))
            if new_move is not None: c.write_memory(ZONE_NPC_TABLE + 4, struct.pack('<H', new_move))
            return time.time() - t0
    return None

MGR=0x8d01f5c; ADDNPC=0x3d41d8; SETANIM=0x397524; SCRATCH=ZONE_NPC_TABLE+0x30*24; GHOST_ID=0xF0
def spawn_ghost(c, gate, model=2, script=0):
    """Crée un personnage neuf via la fonction du jeu (porte d'appel installée). Renvoie (k, slot, acteur)."""
    pk,ps,pa=player_slot(c); tx,ty,tz=f3(c,ps+0x94); py=f3(c,ps+0xEC)[1]
    e=bytearray(0x30)
    struct.pack_into('<HHH',e,0,GHOST_ID,model,0); struct.pack_into('<H',e,0x0a,script); struct.pack_into('<H',e,0x0c,1)
    struct.pack_into('<HH',e,0x18,1,1); e[0x1c:0x22]=b'\xff'*6
    struct.pack_into('<HHf',e,0x28,int(tx),int(tz),py)
    c.write_memory(SCRATCH,bytes(e))
    zone=struct.unpack('<H',c.read_memory(SAVE_SIT,2))[0]
    s=gate.call(c,ADDNPC,MGR,SCRATCH,zone,0,timeout=3)
    c.write_memory(SCRATCH,bytes(0x30))
    for k,sl,act in slots(c):
        if sl==s: return k,sl,act
def place_ghost(c, s, x, y, z):
    """Affichage seulement : la position monde suit l'ami, la case reste hors carte (ni collision ni dialogue)."""
    for off in (0x68,0x94,0xC0): c.write_memory(s+off,struct.pack('<f',1.0)); c.write_memory(s+off+8,struct.pack('<f',1.0))
    pb=struct.pack('<3f',x,y,z); c.write_memory(s+0xEC,pb); c.write_memory(s+0x114,pb)
