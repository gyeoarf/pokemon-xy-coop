"""Simule le plugin d'un ami : marche, s'arrête, court, change de carte, revient."""
import socket, time, sys
s=socket.create_connection(('127.0.0.1',int(sys.argv[2]) if len(sys.argv)>2 else 47811)); s.sendall(b'HELLO 1 0004000000055E00 0\n')
t0=time.time(); dur=float(sys.argv[1]); x=8343.0; d=1
while time.time()-t0<dur:
    t=time.time()-t0; ph=t%20
    zone=0; anim,speed=(4,72) if ph<7 else (2,0) if ph<9 else (5,144) if ph<14 else (2,0)
    if 14<=ph<17: zone=5
    x+=d*speed*0.05
    if x>8487: d=-1
    if x<8343: d=1
    s.sendall(('POS %d %.2f 146.00 10845.00 %.4f %d\n'%(zone,x,1.5708*d,anim)).encode()); time.sleep(0.05)
