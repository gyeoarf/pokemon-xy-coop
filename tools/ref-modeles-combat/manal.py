import struct,sys,mk
def skel(e):
    n=e[0]; p=2+3*(n-1); names=['Origin']
    for i in range(1,n):
        q=e.index(b'\0',p); names.append(e[p:q].decode()); p=q+1
    return names
def channels(m):
    frames,octs,kfl,data=mk.motion_parse(m); i=2; elem=0; d=0; ki=0; ch={}
    while i<len(octs):
        o=octs[i]; i+=1
        if o==1: elem+=3; continue
        if o==5: v=[struct.unpack_from('<f',data,d)[0]]; d+=4
        elif o in (6,7):
            n=len(kfl[ki])+2; ki+=1; st=1 if o==6 else 2
            vals=struct.unpack_from('<%df'%(n*st),data,d); d+=4*n*st; v=list(vals[::st])
        else: v=[{0:0,2:1.5708,3:3.1416,4:-1.5708}[o]]
        ch[(elem//9,elem%9)]=v; elem+=1
    return frames,ch
def analyse(path):
    ents,_=mk.pack_entries(open(path,'rb').read()); names=skel(ents[0]); out=[]
    for i in sorted(ents):
        if not i: continue
        fr,ch=channels(ents[i])
        def amp(pred,comps):
            a=0
            for (b,c),v in ch.items():
                if c in comps and b<len(names) and pred(names[b]) and len(v)>1: a=max(a,max(v)-min(v))
            return a
        loop=all(abs(v[0]-v[-1])<0.02*(1+max(abs(x) for x in v)) for v in ch.values() if len(v)>1)
        leg=lambda n: any(k in n for k in ('Thigh','Leg','Foot','Arm','Hand','Wing'))
        body=lambda n: n in ('Origin','Waist','Hips')
        out.append((i,fr,loop,round(amp(leg,(3,4,5)),2),round(amp(body,(0,1,2)),1),round(amp(body,(3,4,5)),2)))
    return names,out
if __name__=='__main__':
    names,out=analyse(sys.argv[1]); print(len(names),names[:40])
    for r in out: print('  emplacement %2d images %3d boucle %-5s membres %.2f rad, corps déplacé %.1f, corps tourné %.2f'%r)
