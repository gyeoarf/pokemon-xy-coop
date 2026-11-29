"""Recherche de chaînes de pointeurs statiques -> cible (BFS arrière)."""
from memscan import *
STATIC=(0x100000,0x900000)
def load(c):
    h=heap(c).view('<u4'); s=np.frombuffer(c.read_memory(STATIC[0],STATIC[1]-STATIC[0]),dtype=np.uint8).view('<u4')
    vals=np.concatenate([s,h]); addrs=np.concatenate([STATIC[0]+4*np.arange(len(s),dtype=np.int64),HEAP[0]+4*np.arange(len(h),dtype=np.int64)])
    m=(vals>=HEAP[0])&(vals<HEAP[1]); vals=vals[m].astype(np.int64); addrs=addrs[m]
    o=np.argsort(vals,kind='stable'); return vals[o],addrs[o]
def scan(c,target,maxoff=0x400,depth=6,maxnodes=20000):
    vals,addrs=load(c)
    level={target:None}; parents={}  # addr_of_pointer -> (target_node, off)
    frontier=[target]; found=[]
    for d in range(depth):
        nxt=[]
        for t in frontier:
            lo=np.searchsorted(vals,t-maxoff,'left'); hi=np.searchsorted(vals,t,'right')
            for i in range(lo,hi):
                a=int(addrs[i]); v=int(vals[i])
                if a in parents: continue
                parents[a]=(t,t-v)
                if a<STATIC[1]: found.append(a)
                else: nxt.append(a)
        frontier=nxt[:maxnodes]
        print('depth',d+1,'frontier',len(nxt),'static',len(found))
        if found and d>=1: break
    chains=[]
    for a in found:
        ch=[a]; offs=[]; cur=a
        while cur in parents:
            t,off=parents[cur]; offs.append(off); cur=t
            if cur==target: break
        chains.append((a,offs))
    return chains
def resolve(c,base,offs):
    p=struct.unpack('<I',c.read_memory(base,4))[0]
    for o in offs[:-1]:
        p=struct.unpack('<I',c.read_memory(p+o,4))[0]
    return p+offs[-1]

ACTOR_VT=0x7ab31c
def actors(c,table,n=64):
    ps=struct.unpack('<%dI'%n,c.read_memory(table,4*n)); out=[]
    for i,p in enumerate(ps):
        if HEAP[0]<=p<HEAP[1] and struct.unpack('<I',c.read_memory(p,4))[0]==ACTOR_VT: out.append((i,p))
    return out
def validate(c,chains):
    ok=[]
    for a,o in chains:
        try:
            t=resolve(c,a,o)
            if HEAP[0]<=t<HEAP[1] and actors(c,t,16): ok.append((a,o,t))
        except Exception: pass
    return ok
