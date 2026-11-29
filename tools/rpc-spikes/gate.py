"""Porte d'appel : exécute une fonction du jeu sur le fil principal, depuis l'extérieur (RPC d'Azahar).
On détourne une entrée de la table de méthodes des personnages vers un petit code placé dans le
remplissage de fin de .text ; il lit une boîte aux lettres {drapeau, fonction, r0..r3} et appelle."""
import struct, time
import subprocess, tempfile, os
def asm(src):
    """Assemble de l'ARM avec le clang de Xcode et renvoie les octets de .text (code indépendant de la position)."""
    d=tempfile.mkdtemp(); p=os.path.join(d,'a.s'); o=os.path.join(d,'a.o')
    open(p,'w').write('.syntax unified\n.arm\n.text\n'+src+'\n.ltorg\n')
    subprocess.run(['xcrun','clang','--target=armv6k-none-eabi','-c',p,'-o',o],check=True)
    e=open(o,'rb').read()
    shoff,=struct.unpack_from('<I',e,0x20); shentsize,shnum,shstrndx=struct.unpack_from('<HHH',e,0x2e)
    secs=[struct.unpack_from('<10I',e,shoff+i*shentsize) for i in range(shnum)]
    stro=secs[shstrndx][4]
    for sh in secs:
        name=e[stro+sh[0]:e.index(b'\0',stro+sh[0])]
        if name==b'.text': return e[sh[4]:sh[4]+sh[5]]
    raise RuntimeError('pas de .text')
CAVE=0x53bee0; MBOX=0x53bf80; VT=0x5996a8
SRC="""
push {r0-r4, r12, lr}
ldr r12, =%d
str lr, [r12, #36]
str sp, [r12, #40]
ldr r4, [r12, #28]
and r4, r4, #3
add r4, r12, r4, lsl #4
str r0, [r4, #48]
str r1, [r4, #52]
str r2, [r4, #56]
str r3, [r4, #60]
ldr r0, [r12]
cmp r0, #1
bne skip
mov r0, #2
str r0, [r12]
ldr r4, [r12, #4]
ldr r0, [r12, #8]
ldr r1, [r12, #12]
ldr r2, [r12, #16]
ldr r3, [r12, #20]
blx r4
ldr r12, =%d
str r0, [r12, #24]
mov r0, #0
str r0, [r12]
skip:
ldr r0, [r12, #28]
add r0, r0, #1
str r0, [r12, #28]
pop {r0-r4, r12, lr}
ldr r12, =%d
ldr pc, [r12, #32]
""" % (MBOX, MBOX, MBOX)
def install(c, entry):
    orig=struct.unpack('<I',c.read_memory(VT+4*entry,4))[0]
    if orig==CAVE: return None
    enc=asm(SRC)
    assert len(enc)<=MBOX-CAVE
    c.write_memory(MBOX,struct.pack('<11I',0,0,0,0,0,0,0,0,orig,0,0))
    c.write_memory(CAVE,bytes(enc))
    c.write_memory(VT+4*entry,struct.pack('<I',CAVE))
    return orig
def uninstall(c, entry):
    orig=struct.unpack('<I',c.read_memory(MBOX+32,4))[0]
    c.write_memory(VT+4*entry,struct.pack('<I',orig))
def counter(c): return struct.unpack('<I',c.read_memory(MBOX+28,4))[0]
def call(c, func, r0=0, r1=0, r2=0, r3=0, timeout=2.0):
    c.write_memory(MBOX+4,struct.pack('<5I',func,r0&0xffffffff,r1&0xffffffff,r2&0xffffffff,r3&0xffffffff))
    c.write_memory(MBOX,struct.pack('<I',1)); t0=time.time()
    while time.time()-t0<timeout:
        if struct.unpack('<I',c.read_memory(MBOX,4))[0]==0: return struct.unpack('<I',c.read_memory(MBOX+24,4))[0]
        time.sleep(0.002)
    raise TimeoutError('appel non execute')

# --- variante : trampoline à l'entrée d'une fonction (ici SetAnimation, 0x397524) ---
SETANIM=0x397524
def install_entry(c, func=SETANIM, first_insn="push {r4, r5, r6, r7, r8, lr}"):
    src=SRC.split("ldr r12, =%d\nldr pc, [r12, #32]"%MBOX)[0]+first_insn+"\nldr pc, =%d\n"%(func+4)
    enc=asm(src); assert len(enc)<=MBOX-CAVE
    orig=c.read_memory(func,4)
    c.write_memory(MBOX,struct.pack('<11I',0,0,0,0,0,0,0,0,struct.unpack('<I',orig)[0],0,0))
    c.write_memory(CAVE,enc)
    b=0xEA000000|(((CAVE-(func+8))>>2)&0xffffff)
    c.write_memory(func,struct.pack('<I',b))
def uninstall_entry(c, func=SETANIM):
    c.write_memory(func,c.read_memory(MBOX+32,4))

# --- variante retenue : détourner un appel de la boucle principale (une fois par image) ---
MAINLOOP_BL=0x10682c
def install_frame(c, site=MAINLOOP_BL):
    w=struct.unpack('<I',c.read_memory(site,4))[0]
    assert (w&0xFF000000)==0xEB000000, hex(w)
    target=site+8+((((w&0xFFFFFF)^0x800000)-0x800000)<<2)
    if target==CAVE: return target
    enc=asm(SRC); assert len(enc)<=MBOX-CAVE
    c.write_memory(MBOX,struct.pack('<11I',0,0,0,0,0,0,0,0,target,0,0))
    c.write_memory(CAVE,enc)
    c.write_memory(site,struct.pack('<I',0xEB000000|(((CAVE-(site+8))>>2)&0xffffff)))
    return target

def last_args(c):
    n=counter(c); out=[]
    for i in range(4):
        k=(n-1-i)&3; out.append(struct.unpack('<4I',c.read_memory(MBOX+48+16*k,16)))
    return out
