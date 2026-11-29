"""Salon simulé (écho UDP) et client de mesure, pour tester le relais /room à travers le tunnel."""
import socket, statistics, sys, time

if sys.argv[1] == "room":
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.bind(("127.0.0.1", int(sys.argv[2])))
    while True:
        b, a = s.recvfrom(65536)
        s.sendto(b, a)
else:
    port, n = int(sys.argv[2]), int(sys.argv[3])
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.settimeout(3)
    rtts, lost = [], 0
    for i in range(n):
        msg = i.to_bytes(4, "big") + bytes([i % 256]) * 1196
        t0 = time.perf_counter()
        s.sendto(msg, ("127.0.0.1", port))
        try:
            while True:
                b, _ = s.recvfrom(65536)
                if b == msg:
                    rtts.append((time.perf_counter() - t0) * 1000)
                    break
        except socket.timeout:
            lost += 1
        time.sleep(0.02)
    print(f"{n} datagrammes de 1200 octets : {lost} perdus, aller-retour médian {statistics.median(rtts):.0f} ms, max {max(rtts):.0f} ms")
    sys.exit(1 if lost > n // 100 else 0)
