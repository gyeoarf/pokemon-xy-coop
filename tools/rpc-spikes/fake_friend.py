import socket, time, math, sys
s=socket.create_connection(('127.0.0.1',47811)); s.sendall(b'HELLO 1 0004000000055E00 0\n')
t0=time.time(); dur=float(sys.argv[1])
while time.time()-t0<dur:
    t=time.time()-t0; ph=(t*72)%432  # aller-retour de 12 cases à la vitesse de marche
    x=8307+(ph if ph<216 else 432-ph); yaw=1.5708 if ph<216 else -1.5708
    s.sendall(('POS 0 %.2f 146.00 10881.00 %.4f 4\n'%(x,yaw)).encode()); time.sleep(0.05)
