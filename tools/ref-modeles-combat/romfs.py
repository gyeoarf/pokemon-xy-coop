"""Lecture locale d'un dump 3DS déchiffré : RomFS (IVFC niveau 3), archives GARC, textes X/Y.
Sert à construire chez le joueur, à partir de SON jeu, des tables (noms de lieux...). Rien n'est distribué."""
import struct, sys, os
class Rom:
    def __init__(s, path):
        s.f=open(path,'rb'); s.f.seek(0x120); p0=struct.unpack('<I',s.f.read(4))[0]*0x200
        s.f.seek(p0+0x1B0); ro,=struct.unpack('<I',s.f.read(4)); s.romfs=p0+ro*0x200
        s.f.seek(s.romfs); assert s.f.read(4)==b'IVFC'
        s.f.seek(s.romfs+8); mh,=struct.unpack('<I',s.f.read(4))
        s.l3=s.romfs+((0x60+mh+0xFFF)&~0xFFF)
        s.f.seek(s.l3); h=struct.unpack('<10I',s.f.read(40))
        (_,s.dho,s.dhl,s.dmo,s.dml,s.fho,s.fhl,s.fmo,s.fml,s.fdo)=h
        s.f.seek(s.l3+s.dmo); s.dm=s.f.read(s.dml); s.f.seek(s.l3+s.fmo); s.fm=s.f.read(s.fml)
    def _dir(s,off):
        par,sib,child,ffile,nh,nl=struct.unpack_from('<6I',s.dm,off); name=s.dm[off+24:off+24+nl].decode('utf-16-le')
        return name,sib,child,ffile
    def _file(s,off):
        par,sib,do,ds,nh,nl=struct.unpack_from('<IIQQII',s.fm,off); name=s.fm[off+32:off+32+nl].decode('utf-16-le')
        return name,sib,do,ds
    def find(s,path):
        d=0
        parts=path.strip('/').split('/')
        for i,p in enumerate(parts):
            name,sib,child,ffile=s._dir(d)
            if i==len(parts)-1:
                fo=ffile
                while fo!=0xFFFFFFFF:
                    n,fs,do,ds=s._file(fo)
                    if n==p: return do,ds
                    fo=fs
            c=child; found=False
            while c!=0xFFFFFFFF:
                n,cs,cc,cf=s._dir(c)
                if n==p: d=c; found=True; break
                c=cs
            if not found: raise KeyError(path)
        raise KeyError(path)
    def read(s,path):
        do,ds=s.find(path); s.f.seek(s.l3+s.fdo+do); return s.f.read(ds)
def garc(data):
    assert data[:4]==b'CRAG', data[:4]
    hl,=struct.unpack_from('<I',data,4); dataoff,=struct.unpack_from('<I',data,0x10)
    o=hl; assert data[o:o+4]==b'OTAF'; fl,=struct.unpack_from('<I',data,o+4); n,=struct.unpack_from('<H',data,o+8)
    offs=struct.unpack_from('<%dI'%n,data,o+12); b=o+fl; assert data[b:b+4]==b'BTAF'
    out=[]
    for e in offs:
        p=b+12+e; bits,=struct.unpack_from('<I',data,p); p+=4; subs=[]
        for k in range(32):
            if bits>>k&1:
                st,en,ln=struct.unpack_from('<3I',data,p); p+=12; subs.append(data[dataoff+st:dataoff+st+ln])
        out.append(subs)
    return out
def text(data):
    sections,lines,total,ikey,secoff=struct.unpack_from('<HHIII',data,0)
    base=secoff; key=0x7C89; out=[]
    for i in range(lines):
        off,ln,_=struct.unpack_from('<IHH',data,base+4+8*i); k=key; chars=[]
        for j in range(ln):
            c=struct.unpack_from('<H',data,base+off+2*j)[0]^k; k=((k<<3)|(k>>13))&0xFFFF
            if c==0: break
            chars.append(c)
        out.append(''.join(chr(c) if c<0xE000 or c>0xF8FF else '?' for c in chars)); key=(key+0x2983)&0xFFFF
    return out

def lz11(d):
    """Décompression LZ11 (en-tête 0x11, taille sur 24 bits)."""
    assert d[0]==0x11; size=d[1]|d[2]<<8|d[3]<<16; out=bytearray(); p=4
    while len(out)<size:
        flags=d[p]; p+=1
        for b in range(8):
            if len(out)>=size: break
            if flags&(0x80>>b):
                a=d[p]; ind=a>>4
                if ind==0: n=((a&0xF)<<4|d[p+1]>>4)+0x11; disp=((d[p+1]&0xF)<<8|d[p+2])+1; p+=3
                elif ind==1: n=((a&0xF)<<12|d[p+1]<<4|d[p+2]>>4)+0x111; disp=((d[p+2]&0xF)<<8|d[p+3])+1; p+=4
                else: n=ind+1; disp=((a&0xF)<<8|d[p+1])+1; p+=2
                for _ in range(n): out.append(out[-disp])
            else:
                out.append(d[p]); p+=1
    return bytes(out)
