"""Déchiffrement d'un Pokémon au format PK6 (X/Y), d'après la structure publique documentée par PKHeX."""
import struct
ORDER=[(0,1,2,3),(0,1,3,2),(0,2,1,3),(0,3,1,2),(0,2,3,1),(0,3,2,1),(1,0,2,3),(1,0,3,2),(2,0,1,3),(3,0,1,2),(2,0,3,1),(3,0,2,1),
       (1,2,0,3),(1,3,0,2),(2,1,0,3),(3,1,0,2),(2,3,0,1),(3,2,0,1),(1,2,3,0),(1,3,2,0),(2,1,3,0),(3,1,2,0),(2,3,1,0),(3,2,1,0)]
def crypt(data, seed):
    out=bytearray(data)
    for i in range(0,len(out),2):
        seed=(seed*0x41C64E6D+0x6073)&0xFFFFFFFF
        v=struct.unpack_from('<H',out,i)[0]^(seed>>16); struct.pack_into('<H',out,i,v)
    return bytes(out)
def decrypt(ek):
    """ek : 232 octets (boîte) ou 260 (équipe). Renvoie les octets en clair ou None si la somme de contrôle est fausse."""
    ec,=struct.unpack_from('<I',ek,0); chk,=struct.unpack_from('<H',ek,6)
    body=crypt(ek[8:232],ec); sv=((ec>>13)&31)%24
    blocks=[body[i*56:(i+1)*56] for i in range(4)]
    un=[None]*4
    for dst in range(4): un[dst]=blocks[ORDER[sv].index(dst)]
    plain=b''.join(un)
    if sum(struct.unpack('<112H',plain))&0xFFFF!=chk: return None
    out=ek[:8]+plain
    if len(ek)>=260: out+=crypt(ek[232:260],ec)
    return out
def parse(pk):
    d={'species':struct.unpack_from('<H',pk,8)[0],'item':struct.unpack_from('<H',pk,0x0A)[0],'exp':struct.unpack_from('<I',pk,0x10)[0],
       'nickname':pk[0x40:0x58].decode('utf-16-le').split('\0')[0],'moves':struct.unpack_from('<4H',pk,0x5A)}
    if len(pk)>=260:
        d.update(status=struct.unpack_from('<I',pk,0xE8)[0],level=pk[0xEC],hp=struct.unpack_from('<H',pk,0xF0)[0],hpmax=struct.unpack_from('<H',pk,0xF2)[0])
    return d
