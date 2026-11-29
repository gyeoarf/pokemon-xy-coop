#include "MiniSoc.hpp"
#include "Log.hpp"
#include <cstring>
#include <malloc.h>

namespace MiniSoc
{
    static Handle   s_soc = 0;
    static Handle   s_mem = 0;
    static u32     *s_ctx = nullptr;
    static constexpr u32 kCtxSize = 0x10000;
    static constexpr Result kAlreadyInitialized = 0xC8A10BEF; // [H] valeur exacte variable : on traite toute erreur « déjà init » comme non bloquante

    bool IsReady(void) { return s_soc != 0; }

    Result Init(void)
    {
        if (s_soc)
            return 0;

        Result res = srvGetServiceHandle(&s_soc, "soc:U");
        if (R_FAILED(res))
        {
            s_soc = 0;
            return res;
        }

        // Le bloc mémoire n'est pas lu par Azahar (paramètre ignoré), mais on le fournit
        // pour rester conforme au vrai service.
        s_ctx = (u32 *)memalign(0x1000, kCtxSize);
        Result cr = s_ctx ? svcCreateMemoryBlock(&s_mem, (u32)s_ctx, kCtxSize, (MemPerm)0, MEMPERM_READWRITE) : -1;
        if (R_FAILED(cr))
        {
            // Vérifié sous Azahar (2026-11-29) : le tas du plugin (0x06xxxxxx) est refusé par
            // svcCreateMemoryBlock (0xE0A01BF5). Adresse 0 = le noyau fournit la mémoire.
            // Azahar n'utilise pas ce bloc ; sans lui, pas d'InitializeSockets et Connect échoue.
            cr = svcCreateMemoryBlock(&s_mem, 0, kCtxSize, (MemPerm)0, MEMPERM_READWRITE);
        }
        COOP_LOG("soc: bloc memoire %08lx", (unsigned long)cr);
        if (R_SUCCEEDED(cr))
        {
            u32 *cmd = getThreadCommandBuffer();
            cmd[0] = IPC_MakeHeader(0x1, 1, 4);
            cmd[1] = kCtxSize;
            cmd[2] = IPC_Desc_CurProcessId();
            cmd[4] = IPC_Desc_SharedHandles(1);
            cmd[5] = s_mem;
            res = svcSendSyncRequest(s_soc);
            // cmd[1] != 0 : très probablement « déjà initialisé » par le jeu. Pas grave dans Azahar.
            COOP_LOG("soc: InitializeSockets ipc=%08lx res=%08lx", (unsigned long)res, (unsigned long)cmd[1]);
            (void)kAlreadyInitialized;
        }
        return 0;
    }

    void Exit(void)
    {
        // On n'appelle PAS ShutdownSockets : cela fermerait aussi les sockets du jeu.
        if (s_soc) svcCloseHandle(s_soc);
        if (s_mem) svcCloseHandle(s_mem);
        if (s_ctx) free(s_ctx);
        s_soc = s_mem = 0;
        s_ctx = nullptr;
    }

    static int Finish(Result ipc, u32 *cmd)
    {
        if (R_FAILED(ipc)) return -1000;
        if (cmd[1] != 0) return -1001;   // erreur du service lui-même
        return (int)cmd[2];
    }

    int TcpSocket(void)
    {
        if (!s_soc) return -1002;
        u32 *cmd = getThreadCommandBuffer();
        cmd[0] = IPC_MakeHeader(0x2, 3, 2);
        cmd[1] = 2; // AF_INET
        cmd[2] = 1; // SOCK_STREAM
        cmd[3] = 0;
        cmd[4] = IPC_Desc_CurProcessId();
        return Finish(svcSendSyncRequest(s_soc), cmd);
    }

    int Connect(int fd, u32 ip, u16 port)
    {
        u8 addr[0x1C];
        std::memset(addr, 0, sizeof(addr));
        addr[0] = 8;            // longueur
        addr[1] = 2;            // AF_INET
        addr[2] = port >> 8;    // port, ordre réseau
        addr[3] = port & 0xFF;
        addr[4] = (ip >> 24) & 0xFF;
        addr[5] = (ip >> 16) & 0xFF;
        addr[6] = (ip >> 8) & 0xFF;
        addr[7] = ip & 0xFF;

        u32 *cmd = getThreadCommandBuffer();
        cmd[0] = IPC_MakeHeader(0x6, 2, 4);
        cmd[1] = (u32)fd;
        cmd[2] = 8;
        cmd[3] = IPC_Desc_CurProcessId();
        cmd[5] = IPC_Desc_StaticBuffer(8, 0);
        cmd[6] = (u32)addr;
        return Finish(svcSendSyncRequest(s_soc), cmd);
    }

    int SetNonBlocking(int fd, bool enable)
    {
        u32 *cmd = getThreadCommandBuffer();
        cmd[0] = IPC_MakeHeader(0x13, 3, 2);
        cmd[1] = (u32)fd;
        cmd[2] = 4;                 // F_SETFL
        cmd[3] = enable ? 0x4 : 0;  // O_NONBLOCK côté 3DS
        cmd[4] = IPC_Desc_CurProcessId();
        return Finish(svcSendSyncRequest(s_soc), cmd);
    }

    int Recv(int fd, void *buf, u32 len)
    {
        u32 *cmd = getThreadCommandBuffer();
        u32 *sb = getThreadStaticBuffers();
        u8  addr[0x1C];
        u32 saved0 = sb[0], saved1 = sb[1];

        cmd[0] = IPC_MakeHeader(0x7, 4, 4);
        cmd[1] = (u32)fd;
        cmd[2] = len;
        cmd[3] = 0;     // flags
        cmd[4] = 0;     // pas d'adresse source demandée
        cmd[5] = IPC_Desc_CurProcessId();
        cmd[7] = IPC_Desc_Buffer(len, IPC_BUFFER_W);
        cmd[8] = (u32)buf;
        sb[0] = IPC_Desc_StaticBuffer(0, 0);
        sb[1] = (u32)addr;
        Result r = svcSendSyncRequest(s_soc);
        sb[0] = saved0; sb[1] = saved1;
        return Finish(r, cmd);
    }

    int Send(int fd, const void *buf, u32 len)
    {
        u8 addr[0x1C];
        std::memset(addr, 0, sizeof(addr));
        u32 *cmd = getThreadCommandBuffer();
        cmd[0] = IPC_MakeHeader(0x9, 4, 6);
        cmd[1] = (u32)fd;
        cmd[2] = len;
        cmd[3] = 0;
        cmd[4] = 0;
        cmd[5] = IPC_Desc_CurProcessId();
        cmd[7] = IPC_Desc_StaticBuffer(0, 1);
        cmd[8] = (u32)addr;
        cmd[9] = IPC_Desc_Buffer(len, IPC_BUFFER_R);
        cmd[10] = (u32)buf;
        return Finish(svcSendSyncRequest(s_soc), cmd);
    }

    int Close(int fd)
    {
        u32 *cmd = getThreadCommandBuffer();
        cmd[0] = IPC_MakeHeader(0xB, 1, 2);
        cmd[1] = (u32)fd;
        cmd[2] = IPC_Desc_CurProcessId();
        return Finish(svcSendSyncRequest(s_soc), cmd);
    }
}
