import struct
from romfs import Rom,garc
import icons
lz=getattr(icons,'lz11',None) or getattr(icons,'unlz11',None)
class BM:
    def __init__(s,rom='../roms/pokemon-x.3ds'):
        r=s.r=Rom(rom); do,ds=r.find('a/0/0/7'); s.base=r.l3+r.fdo+do
        r.f.seek(s.base); h=r.f.read(0x1c); hl,=struct.unpack_from('<I',h,4); s.dataoff,=struct.unpack_from('<I',h,0x10)
        r.f.seek(s.base+hl); o=r.f.read(12); fl,=struct.unpack_from('<I',o,4); s.n,=struct.unpack_from('<H',o,8)
        r.f.seek(s.base+hl+12); s.offs=struct.unpack('<%dI'%s.n,r.f.read(4*s.n)); s.b=s.base+hl+fl
    def ent(s,i):
        r=s.r; r.f.seek(s.b+12+s.offs[i]); bits,st,en,ln=struct.unpack('<4I',r.f.read(16)); r.f.seek(s.base+s.dataoff+st); d=r.f.read(ln)
        return lz(d) if d[:1]==b'\x11' else d
def cont(b):
    k,=struct.unpack_from('<H',b,2); of=struct.unpack_from('<%dI'%(k+1),b,4); return [b[of[j]:of[j+1]] for j in range(k)]
def field(i,rom='../roms/pokemon-x.3ds'):
    return cont(lz(garc(Rom(rom).read('a/0/2/1'))[i][0]))
