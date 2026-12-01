"""Chaîne complète de référence : modèle de combat (a/0/0/7) -> modèle de carte « MM » compressé, prêt pour a/0/2/1.
usage: convert.py <espèce> [forme] [réduction=2]  -> dumps/conv/<espèce>_<forme>.mm.lz + sommes SHA-256"""
import struct,sys,os,json,hashlib
import bchcat,mk
from bm import BM,cont
from romfs import lz11
def meta_floats(b,name):
    h,s,rel=bchcat.parse(b); so=bytes(s['strings']).find(name.encode()+b'\0'); C=s['contents']
    for r in rel:
        if (r>>25)==1:                      # source contenu, cible chaînes : décalage en octets
            p=r&0x1FFFFFF
            if struct.unpack_from('<I',C,p)[0]==so:
                typ,cnt,vp=struct.unpack_from('<HHI',C,p+4); return struct.unpack_from('<%df'%cnt,C,vp)
def scale_for(model):
    cm=meta_floats(model,'$CmHeight')[0]; top=meta_floats(model,'$BBoxMinMax')[4]
    k=0.258; k=min(k,50.0/top); k=max(k,8.0/top); return k,cm,top
def convert(species,form=0,f=2,b=None):
    D=os.path.expanduser('~/pokexy-coop/dumps/'); idx=json.load(open(D+'bch/index.json')); e=idx['%d_%d'%(species,form)]; b=b or BM()
    model=cont(b.ent(e))[0]; tex=cont(b.ent(e+2))[0]; pb,ex=mk.pack_entries(cont(b.ent(e+5))[0]); pk,_=mk.pack_entries(cont(b.ent(e+6))[0])
    k,cm,top=scale_for(model)
    walk=pk.get(26) or pk.get(24) or pb[1]
    bch=bchcat.merge(model,bchcat.shrink_textures(tex,f))
    pack=mk.pack_multi({0:pb[0],1:pb[1],3:walk,4:walk,80:pb[1]},ex,k)
    m=mk.mm([bch,pack]); c=mk.lz11c(m); assert lz11(c)==m
    sha=lambda x: hashlib.sha256(x).hexdigest()
    rep=dict(espece=species,forme=form,entree=e,echelle=round(k,6),cm=cm,haut=round(top,3),
             entrees={n:(len(x),sha(x)) for n,x in (('modele.bch',model),('textures.bch',tex))},
             sorties={n:(len(x),sha(x)) for n,x in (('fusion.bch',bch),('paquet.anim',pack),('mm',m))})
    return c,m,bch,pack,rep
if __name__=='__main__':
    sp=int(sys.argv[1]); fo=int(sys.argv[2]) if len(sys.argv)>2 else 0; f=int(sys.argv[3]) if len(sys.argv)>3 else 2
    c,m,bch,pack,rep=convert(sp,fo,f); O=os.path.expanduser('~/pokexy-coop/dumps/conv/'); os.makedirs(O,exist_ok=True); p='%s%d_%d'%(O,sp,fo)
    open(p+'.mm.lz','wb').write(c); open(p+'.mm','wb').write(m); open(p+'.fusion.bch','wb').write(bch); open(p+'.paquet','wb').write(pack); json.dump(rep,open(p+'.json','w'),indent=1)
    print(json.dumps(rep))
