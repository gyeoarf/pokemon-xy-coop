#include "LocalLink.hpp"
#include "MiniSoc.hpp"
#include "Log.hpp"
#include <CTRPluginFramework.hpp>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <deque>

using namespace CTRPluginFramework;

namespace LocalLink
{
    static LightLock            s_lock;
    static Snapshot             s_state;
    static std::deque<std::string> s_outbox;
    static volatile bool        s_run = false;
    static ThreadEx            *s_thread = nullptr;
    static u16                  s_port = kPort;

    // Port du compagnon : 47810, ou le nombre écrit dans sdmc:/luma/plugins/coop-port.txt (deux jeux
    // sur un même ordinateur : chaque Azahar a sa propre carte SD, chaque compagnon son -plugin-addr).
    static void LoadPort(void)
    {
        File f;
        if (File::Open(f, "/luma/plugins/coop-port.txt", File::READ) != 0)
            return;
        char buf[16] = {0};
        f.Read(buf, sizeof(buf) - 1);
        f.Close();
        long v = strtol(buf, nullptr, 10);
        if (v > 0 && v < 65536)
            s_port = (u16)v;
        COOP_LOG("lien: port du compagnon %u (coop-port.txt)", (unsigned)s_port);
    }

    static u64 NowMs(void) { return svcGetSystemTick() / CPU_TICKS_PER_MSEC; }

    Snapshot Get(void)
    {
        LightLock_Lock(&s_lock);
        Snapshot copy = s_state;
        LightLock_Unlock(&s_lock);
        return copy;
    }

    void SendLine(const std::string &line)
    {
        LightLock_Lock(&s_lock);
        if (s_state.connected && s_outbox.size() < 64)
            s_outbox.push_back(line + "\n");
        LightLock_Unlock(&s_lock);
    }

    static void SetError(const char *what, int code)
    {
        char buf[64];
        snprintf(buf, sizeof(buf), "%s (%d)", what, code);
        COOP_LOG("lien: %s", buf);
        LightLock_Lock(&s_lock);
        s_state.lastError = buf;
        s_state.connected = false;
        s_state.near = false;
        LightLock_Unlock(&s_lock);
    }

    // Traite une ligne reçue du compagnon.
    static void HandleLine(const char *line, u64 pingSentAt, u32 pingSeq)
    {
        LightLock_Lock(&s_lock);
        s_state.linesIn++;
        if (!strncmp(line, "PONG ", 5))
        {
            if ((u32)strtoul(line + 5, nullptr, 10) == pingSeq)
                s_state.rttMs = (u32)(NowMs() - pingSentAt);
        }
        else if (!strncmp(line, "TOP ", 4))
            s_state.top = line + 4;
        else if (!strncmp(line, "BOT ", 4))
            s_state.bottom = line + 4;
        else if (!strncmp(line, "MARK ", 5))
        {
            if (line[5] == '-')
                s_state.markVisible = false;
            else
            {
                char *end = nullptr;
                s_state.markX = (int)strtol(line + 5, &end, 10);
                s_state.markY = (int)strtol(end, &end, 10);
                while (end && *end == ' ') end++;
                s_state.markLabel = end ? end : "";
                s_state.markVisible = true;
            }
        }
        else if (!strncmp(line, "CHAT ", 5))
        {
            s_state.chat.push_back(line + 5);
            if (s_state.chat.size() > 6)
                s_state.chat.erase(s_state.chat.begin());
        }
        else if (!strncmp(line, "NEAR ", 5))
        {
            s_state.near = line[5] == '1';
            s_state.nearName = (s_state.near && strlen(line) > 7) ? line + 7 : "";
        }
        else if (!strncmp(line, "FTEAM ", 6))
        {
            int n = (int)strtol(line + 6, nullptr, 10);
            s_state.teamCount = n < 0 ? 0 : (n > 6 ? 6 : n);
            for (auto &t : s_state.team) t.clear();
        }
        else if (!strncmp(line, "SLL ", 4))
        {
            char *end = nullptr;
            int i = (int)strtol(line + 4, &end, 10);
            if (i >= 0 && i < (int)s_state.soul.size() && end && *end == ' ')
                s_state.soul[i] = end + 1;
        }
        else if (!strncmp(line, "SL ", 3))
        {
            int n = (int)strtol(line + 3, nullptr, 10);
            s_state.soul.assign(n < 0 ? 0 : (n > 24 ? 24 : n), std::string());
        }
        else if (!strncmp(line, "FMON ", 5))
        {
            char *end = nullptr;
            int i = (int)strtol(line + 5, &end, 10);
            if (i >= 0 && i < 6 && end && *end == ' ')
                s_state.team[i] = end + 1;
        }
        LightLock_Unlock(&s_lock);

        if (!strncmp(line, "NOTIFY ", 7))
            OSD::Notify(line + 7);
    }

    // Une session : connexion, échanges, jusqu'à la coupure.
    static void RunSession(void)
    {
        int fd = MiniSoc::TcpSocket();
        if (fd < 0) { SetError("socket", fd); return; }

        int r = MiniSoc::Connect(fd, 0x7F000001, s_port);
        static int lastR = 12345;
        if (r != lastR) { COOP_LOG("lien: socket %d connect %d", fd, r); lastR = r; }
        if (r < 0) { SetError("compagnon absent", r); MiniSoc::Close(fd); return; }
        MiniSoc::SetNonBlocking(fd, true);

        LightLock_Lock(&s_lock);
        s_state.connected = true;
        s_state.lastError.clear();
        s_outbox.clear();
        LightLock_Unlock(&s_lock);

        char hello[96];
        snprintf(hello, sizeof(hello), "HELLO %d %016llX %u\n", kProtocolVersion,
                 Process::GetTitleID(), (unsigned)Process::GetVersion());
        MiniSoc::Send(fd, hello, strlen(hello));

        char    rx[1024];
        u32     rxLen = 0;
        u32     pingSeq = 0;
        u64     pingSentAt = 0;
        u64     lastPing = 0;

        while (s_run)
        {
            // 1) lecture non bloquante
            char tmp[256];
            int n = MiniSoc::Recv(fd, tmp, sizeof(tmp));
            if (n == 0) { SetError("compagnon parti", 0); break; }
            if (n < 0 && n != MiniSoc::kEAGAIN) { SetError("recv", n); break; }
            for (int i = 0; i < n; i++)
            {
                char c = tmp[i];
                if (c == '\r') continue;
                if (c == '\n' || rxLen == sizeof(rx) - 1)
                {
                    rx[rxLen] = 0;
                    if (rxLen) HandleLine(rx, pingSentAt, pingSeq);
                    rxLen = 0;
                }
                else rx[rxLen++] = c;
            }

            // 2) ping toutes les secondes (mesure de l'aller-retour local)
            u64 now = NowMs();
            if (now - lastPing >= 1000)
            {
                lastPing = now;
                pingSentAt = now;
                char ping[32];
                snprintf(ping, sizeof(ping), "PING %lu\n", (unsigned long)++pingSeq);
                if (MiniSoc::Send(fd, ping, strlen(ping)) < 0) { SetError("send", 0); break; }
            }

            // 3) file d'envoi
            for (;;)
            {
                std::string line;
                LightLock_Lock(&s_lock);
                if (!s_outbox.empty()) { line = s_outbox.front(); s_outbox.pop_front(); s_state.linesOut++; }
                LightLock_Unlock(&s_lock);
                if (line.empty()) break;
                MiniSoc::Send(fd, line.c_str(), line.size());
            }

            svcSleepThread(10 * 1000 * 1000LL); // 10 ms
        }
        MiniSoc::Close(fd);
        LightLock_Lock(&s_lock);
        s_state.connected = false;
        s_state.near = false;
        LightLock_Unlock(&s_lock);
    }

    static void ThreadMain(void *)
    {
        Result res = MiniSoc::Init();
        if (R_FAILED(res)) { SetError("soc:U indisponible", (int)res); return; }

        while (s_run)
        {
            RunSession();
            // Reconnexion automatique toutes les 2 s (compagnon lancé après le jeu, crash, etc.)
            for (int i = 0; i < 20 && s_run; i++)
                svcSleepThread(100 * 1000 * 1000LL);
        }
    }

    void Start(void)
    {
        if (s_run) return;
        LightLock_Init(&s_lock);
        LoadPort();
        s_run = true;
        s_thread = new ThreadEx(ThreadMain, 0x4000, 0x30, -1);
        s_thread->Start(nullptr);
    }

    void Stop(void)
    {
        s_run = false;
        if (s_thread) { s_thread->Join(true); delete s_thread; s_thread = nullptr; }
        MiniSoc::Exit();
    }
}
