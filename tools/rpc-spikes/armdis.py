import os, sys, struct, numpy as np
from capstone import *
# Dump du code de VOTRE jeu (jamais versionné) : chemin en argument ou variable XY_CODE_DUMP.
full=open(sys.argv[1] if len(sys.argv) > 1 else os.environ['XY_CODE_DUMP'],'rb').read()
w=np.frombuffer(full,dtype='<u4'); md=Cs(CS_ARCH_ARM,CS_MODE_ARM)
def callers(t):
    i=np.flatnonzero((w&0x0E000000)==0x0A000000)
    tg=0x100000+4*i+8+((((w[i].astype(np.int64)&0xFFFFFF)^0x800000)-0x800000)<<2)
    return [(0x100000+4*int(j),'bl' if (int(w[j])>>24)&1 else 'b') for j in i[tg==t]]
def dis(a,n):
    for x in md.disasm(full[a-0x100000:a-0x100000+4*n],a): print(hex(x.address),x.mnemonic,x.op_str)
def fstart(a):
    while a>0x100000:
        v=struct.unpack_from('<I',full,a-0x100000)[0]
        if (v&0xFFFF0000)==0xE92D0000 and (v&0x4000): return a
        a-=4
if __name__=='__main__':
    cmd=sys.argv[1]; a=int(sys.argv[2],16)
    if cmd=='callers': print([(hex(x),k,hex(fstart(x))) for x,k in callers(a)])
    elif cmd=='dis': dis(a,int(sys.argv[3]))
