"""Fabrication locale (jamais distribuée) d'un modèle de carte « MM » à partir d'un modèle de combat, et réécriture d'une archive GARC."""
import struct
def lz11c(d):
    out=bytearray(b'\x11'+len(d).to_bytes(3,'little')); n=len(d); i=0; tab={}
    while i<n:
        flagpos=len(out); out.append(0); flag=0
        for bit in range(8):
            if i>=n: break
            best=0;bo=0
            if i+3<=n:
                key=d[i:i+3]; cands=tab.get(key,())
                for p in reversed(cands[-16:]):
                    if i-p>0x1000: break
                    l=3; m=min(n-i,0x110)
                    while l<m and d[p+l]==d[i+l]: l+=1
                    if l>best: best=l;bo=i-p
                    if l==m: break
            if best>=3:
                flag|=0x80>>bit; disp=bo-1
                if best<=0x10: out+=bytes([((best-1)<<4)|(disp>>8),disp&0xFF])
                else:
                    l=best-0x11; out+=bytes([(l>>4)&0xF,((l&0xF)<<4)|(disp>>8),disp&0xFF])
                for k in range(best):
                    if i+3<=n: tab.setdefault(d[i:i+3],[]).append(i)
                    i+=1
            else:
                if i+3<=n: tab.setdefault(d[i:i+3],[]).append(i)
                out.append(d[i]); i+=1
        out[flagpos]=flag
    while len(out)%4: out.append(0)
    return bytes(out)
def al(b,a,fill=b'\0'):
    return b+fill*((-len(b))%a)
def pack(src,slots,n=173):
    """src : paquet d'animations de combat ; slots : {emplacement carte: emplacement source}"""
    sn,=struct.unpack_from('<I',src,0); so=list(struct.unpack_from('<%dI'%sn,src,4)); extra=src[4+4*sn:4+4*sn+4]
    ends=sorted([o for o in so if o]+[len(src)])
    def ent(i): o=so[i]; return src[o:ends[ends.index(o)+1]]
    offs=[0]*n; body=b''; base=4+4*n+4
    for dst in sorted(slots):
        e=al(ent(slots[dst]),4); offs[dst]=base+len(body); body+=e
    return struct.pack('<I%dI'%n,n,*offs)+extra+body
def mm(files):
    n=len(files); offs=[]; body=b''; base=0x80
    for f in files: offs.append(base+len(body)); body+=al(f,0x80)
    offs.append(base+len(body))
    return al(b'MM'+struct.pack('<H%dI'%(n+1),n,*offs),0x80)+body
def garc_replace(data,repl):
    """repl : {index: nouveaux octets (déjà compressés)} ; renvoie la nouvelle archive."""
    hl,=struct.unpack_from('<I',data,4); dataoff,=struct.unpack_from('<I',data,0x10)
    o=hl; fl,=struct.unpack_from('<I',data,o+4); n,=struct.unpack_from('<H',data,o+8)
    offs=struct.unpack_from('<%dI'%n,data,o+12); b=o+fl; bl,=struct.unpack_from('<I',data,b+4)
    files=[]
    for i,e in enumerate(offs):
        p=b+12+e; bits,st,en,ln=struct.unpack_from('<4I',data,p); assert bits==1
        files.append(repl.get(i,data[dataoff+st:dataoff+st+ln]))
    fatb=bytearray(data[b:b+bl]); body=bytearray(); big=0
    for i,e in enumerate(offs):
        st=len(body); body+=files[i]; en_=len(body)
        while len(body)%4: body.append(0xFF)
        struct.pack_into('<3I',fatb,12+e+4,st,len(body),len(files[i])); big=max(big,len(files[i]))
    fimb=bytearray(data[b+bl:dataoff]); struct.pack_into('<I',fimb,8,len(body))
    head=bytearray(data[:b]); out=head+fatb+fimb+body
    struct.pack_into('<I',out,0x14,len(out)); struct.pack_into('<I',out,0x18,max(big,struct.unpack_from('<I',data,0x18)[0]))
    return bytes(out)

def motion_parse(m):
    oc,frames=struct.unpack_from('<HH',m,0); p=4; octs=[]; cur=0
    for i in range(oc):
        if i&7==0: cur=int.from_bytes(m[p:p+3],'little'); p+=3
        octs.append(cur&7); cur>>=3
    f16=frames>0xFF
    if f16 and p&1: p+=1
    kfl=[]
    for o in octs:
        if o>5:
            if f16: c,=struct.unpack_from('<H',m,p); p+=2; l=list(struct.unpack_from('<%dH'%c,m,p)); p+=2*c
            else: c=m[p]; p+=1; l=list(m[p:p+c]); p+=c
            kfl.append(l)
    p=(p+3)&~3
    return frames,octs,kfl,m[p:]
def motion_build(frames,octs,kfl,data):
    out=bytearray(struct.pack('<HH',len(octs),frames))
    for i in range(0,len(octs),8):
        v=0
        for j,o in enumerate(octs[i:i+8]): v|=o<<(3*j)
        out+=v.to_bytes(3,'little')
    f16=frames>0xFF
    if f16 and len(out)&1: out.append(0)
    for l in kfl:
        if f16: out+=struct.pack('<H%dH'%len(l),len(l),*l)
        else: out+=bytes([len(l)]+l)
    while len(out)%4: out.append(0)
    return bytes(out)+data
def motion_scale(m,k):
    """Met l'os 0 (Origin) à l'échelle k : translation et échelle. Renvoie l'animation réécrite."""
    frames,octs,kfl,data=motion_parse(m)
    no=octs[:2]; nd=bytearray(); nk=[]; i=2; elem=0; d=0; ki=0
    def take(o,scale):
        nonlocal d,ki
        if o==5:
            v,=struct.unpack_from('<f',data,d); d+=4; return struct.pack('<f',v*scale)
        if o in (6,7):
            n=(len(kfl[ki])+2)*(1 if o==6 else 2); nk.append(kfl[ki]); ki+=1
            vals=struct.unpack_from('<%df'%n,data,d); d+=4*n; return struct.pack('<%df'%n,*[v*scale for v in vals])
        return b''
    while i<len(octs):
        o=octs[i]; i+=1
        if o==1:
            if elem==6:   # échelle de l'os 0 absente : on la crée
                no+=[5,5,5]; nd+=struct.pack('<3f',k,k,k)
            else: no.append(1)
            elem+=3
        else:
            sc=k if elem<3 or 6<=elem<9 else 1.0
            if 6<=elem<9 and o==0: no.append(5); nd+=struct.pack('<f',0.0)
            else: no.append(o); nd+=take(o,sc)
            elem+=1
    assert d<=len(data), (d,len(data))
    return motion_build(frames,no,nk,bytes(nd)+data[d:])
def pack_scaled(src,slots,k,n=173):
    sn,=struct.unpack_from('<I',src,0); so=list(struct.unpack_from('<%dI'%sn,src,4)); extra=src[4+4*sn:4+4*sn+4]
    ends=sorted([o for o in so if o]+[len(src)])
    def ent(i): o=so[i]; return src[o:ends[ends.index(o)+1]]
    offs=[0]*n; body=b''; base=4+4*n+4
    for dst in sorted(slots):
        e=ent(slots[dst])
        if dst!=0 and k!=1: e=motion_scale(e,k)
        e=al(e,4); offs[dst]=base+len(body); body+=e
    return struct.pack('<I%dI'%n,n,*offs)+extra+body

def pack_entries(src):
    sn,=struct.unpack_from('<I',src,0); so=list(struct.unpack_from('<%dI'%sn,src,4)); extra=src[4+4*sn:4+4*sn+4]
    ends=sorted([o for o in so if o]+[len(src)])
    return {i:src[so[i]:ends[ends.index(so[i])+1]] for i in range(sn) if so[i]},extra
def pack_multi(items,extra,k=1.0,n=173):
    """items : {emplacement: octets de l'entrée} (0 = squelette)."""
    offs=[0]*n; body=b''; base=4+4*n+4
    for dst in sorted(items):
        e=items[dst]
        if dst!=0 and k!=1: e=motion_scale(e,k)
        e=al(e,4); offs[dst]=base+len(body); body+=e
    return struct.pack('<I%dI'%n,n,*offs)+extra+body

def garc_append(data,extra):
    """Ajoute des entrées (octets déjà compressés) à la fin d'une archive GARC v4 ; renvoie (archive, premier index ajouté)."""
    hl,=struct.unpack_from('<I',data,4); dataoff,=struct.unpack_from('<I',data,0x10)
    o=hl; fl,=struct.unpack_from('<I',data,o+4); n,=struct.unpack_from('<H',data,o+8)
    offs=struct.unpack_from('<%dI'%n,data,o+12); b=o+fl
    files=[]
    for e in offs:
        bits,st,en,ln=struct.unpack_from('<4I',data,b+12+e); assert bits==1; files.append(data[dataoff+st:dataoff+st+ln])
    first=len(files); files+=list(extra); N=len(files)
    fato=b'OTAF'+struct.pack('<IHH',12+4*N,N,0xFFFF)+struct.pack('<%dI'%N,*[16*i for i in range(N)])
    body=bytearray(); ents=bytearray(); big=0
    for f in files:
        st=len(body); body+=f
        while len(body)%4: body.append(0xFF)
        ents+=struct.pack('<4I',1,st,len(body),len(f)); big=max(big,len(f))
    fatb=b'BTAF'+struct.pack('<II',12+len(ents),N)+bytes(ents)
    fimb=b'BMIF'+struct.pack('<II',12,len(body))
    head=bytearray(data[:hl]); doff=hl+len(fato)+len(fatb)+12
    struct.pack_into('<I',head,0x10,doff); struct.pack_into('<I',head,0x14,doff+len(body)); struct.pack_into('<I',head,0x18,max(big,struct.unpack_from('<I',data,0x18)[0]))
    return bytes(head)+fato+fatb+fimb+bytes(body),first
