"""Fusion locale d'un BCH v7 de modèle de combat et de son BCH de textures, sans réécriture complète :
chaque section du second fichier est ajoutée à la suite de celle du premier, et les relocations sont décalées.
Référence simple pour un portage. Rien du jeu n'est distribué."""
import struct,sys
SEC=['contents','strings','commands','raw']
def parse(b):
    assert b[:4]==b'BCH\0' and b[4]==7, 'BCH v7 attendu'
    a=struct.unpack_from('<5I5I2I',b,8)
    h=dict(addr=dict(zip(SEC+['reloc'],a[:5])),len=dict(zip(SEC+['reloc'],a[5:10])),uninit=a[10:12],ver=b[4:8])
    s={k:bytearray(b[h['addr'][k]:h['addr'][k]+h['len'][k]]) for k in SEC}
    rel=list(struct.unpack_from('<%dI'%(h['len']['reloc']//4),b,h['addr']['reloc']))
    return h,s,rel
def tsec(t):   # type de cible -> section
    return {0:'contents',1:'strings',2:'commands',3:'commands'}.get(t,'raw')
def al(n,a): return (n+a-1)//a*a
def dims(cmd_words):
    """Cherche le registre de dimension de texture (0x82, 0x92, 0x9A) dans un bloc de commandes ; renvoie l'indice du mot de données."""
    out=[]
    for i in range(1,len(cmd_words),2):
        if cmd_words[i]&0xFFFF in (0x82,0x92,0x9A): out.append(i-1)
    return out
MORT=[0]*64
for i in range(64):
    x=y=0
    for bb in range(3): x|=((i>>(2*bb))&1)<<bb; y|=((i>>(2*bb+1))&1)<<bb
    MORT[i]=y*8+x
def shrink_rgba8(px,w,h,f):
    nw,nh=w//f,h//f; img=bytearray(w*h*4); o=0
    for ty in range(0,h,8):
        for tx in range(0,w,8):
            for i in range(64):
                x=tx+MORT[i]%8; y=ty+MORT[i]//8; img[(y*w+x)*4:(y*w+x)*4+4]=px[o:o+4]; o+=4
    np=bytearray(nw*nh*4)
    for y in range(nh):
        for x in range(nw):
            for c in range(4):
                s=0
                for dy in range(f):
                    r=((y*f+dy)*w+x*f)*4+c
                    for dx in range(f): s+=img[r+dx*4]
                np[(y*nw+x)*4+c]=s//(f*f)
    out=bytearray(nw*nh*4); o=0
    for ty in range(0,nh,8):
        for tx in range(0,nw,8):
            for i in range(64):
                x=tx+MORT[i]%8; y=ty+MORT[i]//8; out[o:o+4]=np[(y*nw+x)*4:(y*nw+x)*4+4]; o+=4
    return bytes(out)
def shrink_textures(b,f):
    """Réduit de f les textures RGBA8 d'un BCH de textures seul. Renvoie le nouveau fichier."""
    h,s,rel=parse(b); C=s['contents']; ptab,n,_=struct.unpack_from('<3I',C,0x24)
    texs=[]
    for i in range(n):
        t,=struct.unpack_from('<I',C,ptab+4*i)
        u0,l0,u1,l1,u2,l2,fmt=struct.unpack_from('<6IB',C,t)
        texs.append((t,[(u0,l0),(u1,l1),(u2,l2)],fmt))
    # adresses des données : dans le bloc de commandes de l'unité 0, registre 0x85 (adresse), 0x82 (dimension), 0x8E (format)
    newraw=bytearray(); remap={}
    info=[]
    for t,units,fmt in texs:
        w=h_=addr=None
        cw=struct.unpack_from('<%dI'%units[0][1],s['commands'],units[0][0])
        for i in range(1,len(cw),2):
            r=cw[i]&0xFFFF
            if r==0x82: w,h_=cw[i-1]>>16,cw[i-1]&0xFFFF
            if r==0x85: addr=cw[i-1]
        info.append((t,units,fmt,w,h_,addr))
    for t,units,fmt,w,h_,addr in sorted(info,key=lambda x:x[5]):
        bpp={0:32,1:24,2:16,3:16,4:16,5:16,6:16,7:8,8:8,9:8,10:4,11:4,12:4,13:8}[fmt]
        size=w*h_*bpp//8; px=bytes(s['raw'][addr:addr+size]); nw,nh=w,h_
        if fmt==0 and f>1 and w//f>=8 and h_//f>=8: px=shrink_rgba8(px,w,h_,f); nw,nh=w//f,h_//f
        while len(newraw)%0x80: newraw.append(0)
        na=len(newraw); newraw+=px; remap[addr]=na
        for (u,l),regs in zip(units,((0x82,0x85),(0x92,0x95),(0x9A,0x9D))):
            cw=list(struct.unpack_from('<%dI'%l,s['commands'],u))
            for i in range(1,len(cw),2):
                r=cw[i]&0xFFFF
                if r==regs[0]: cw[i-1]=(nw<<16)|nh
                if r==regs[1]: cw[i-1]=na
            struct.pack_into('<%dI'%l,s['commands'],u,*cw)
    s['raw']=newraw
    return build(h['ver'],s,rel,h['uninit'])
def build(ver,s,rel,uninit):
    out=bytearray(b'BCH\0'+bytes(ver)[0:4]); out[4:8]=ver
    a={}; pos=0x38; body=bytearray()
    for k,algn in (('contents',1),('strings',1),('commands',0x10),('raw',0x80)):
        while (0x38+len(body))%algn: body.append(0)
        a[k]=0x38+len(body); body+=s[k]
    a['reloc']=0x38+len(body); body+=struct.pack('<%dI'%len(rel),*rel)
    hd=struct.pack('<5I5I2I',a['contents'],a['strings'],a['commands'],a['raw'],a['reloc'],len(s['contents']),len(s['strings']),len(s['commands']),len(s['raw']),4*len(rel),*uninit)
    return bytes(out[:8])+hd+bytes(body)
def merge(model,tex):
    hm,sm,rm=parse(model); ht,st,rt=parse(tex)
    shift={}
    for k,algn in (('contents',4),('strings',1),('commands',4),('raw',0x80)):
        while len(sm[k])%algn: sm[k].append(0)
        shift[k]=len(sm[k]); sm[k]+=st[k]
    seen=set(r for r in rm)
    for r in rt:
        t=(r>>25)&0xF; src=r>>29; off=r&0x1FFFFFF
        ssec=tsec(src) if src!=1 else 'strings'; tgt=tsec(t)
        byteoff=off if t==1 else off<<2
        p=shift[ssec]+byteoff
        v,=struct.unpack_from('<I',sm[ssec],p); struct.pack_into('<I',sm[ssec],p,v+shift[tgt])
        noff=p if t==1 else p>>2
        assert t==1 or p%4==0
        rm.append(noff|(r&0xFE000000))
    # dictionnaire des textures du modèle = celui du fichier de textures
    C=sm['contents']; tp,tn,tt=struct.unpack_from('<3I',st['contents'],0x24)
    assert struct.unpack_from('<3I',C,0x24)[1]==0, 'le modèle a déjà des textures'
    struct.pack_into('<3I',C,0x24,tp+shift['contents'],tn,tt+shift['contents'])
    for o in (0x24,0x2C):
        e=(o>>2)
        if e not in seen: rm.append(e)
    return build(hm['ver'],sm,rm,hm['uninit'])
if __name__=='__main__':
    m=open(sys.argv[1],'rb').read(); t=open(sys.argv[2],'rb').read(); f=int(sys.argv[4]) if len(sys.argv)>4 else 2
    out=merge(m,shrink_textures(t,f)); open(sys.argv[3],'wb').write(out); print('écrit',len(out))
