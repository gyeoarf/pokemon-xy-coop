#include "LocalLink.hpp"
#include "MiniSoc.hpp"
#include "Log.hpp"
#include "SoulGuard.hpp"
#include "LoopProbe.hpp"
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
        if (code != 0)
            snprintf(buf, sizeof(buf), "%s (%d)", what, code);
        else
            snprintf(buf, sizeof(buf), "%s", what);
        COOP_LOG("lien: %s", buf);
        LightLock_Lock(&s_lock);
        s_state.lastError = buf;
        s_state.connected = false;
        s_state.near = false;
        LightLock_Unlock(&s_lock);
    }

    // Traite une ligne reçue du compagnon (LinkState.cpp, testé sur l'ordinateur).
    static ImageStore           s_images;   // protégé par s_imgLock (gros, à part du Snapshot)
    static LightLock            s_imgLock;

    std::shared_ptr<const Image> GetImage(const std::string &key)
    {
        LightLock_Lock(&s_imgLock);
        auto img = s_images.Get(key);
        LightLock_Unlock(&s_imgLock);
        return img;
    }

    static void HandleLine(const char *line, u64 pingSentAt, u32 pingSeq)
    {
        if (strncmp(line, "SLGUARD", 7) == 0 && (line[7] == 0 || line[7] == ' '))
        {
            SoulGuard::SetList(line + 7); // Soul Link : Pokémon tenus à l'écart (détours du jeu)
            return;
        }
        if (strcmp(line, "LOOPPROBE") == 0) // essai du crochet de boucle (COOP_CROCHET_ESSAI=1)
        {
            LoopProbe::Enable();
            return;
        }
        if (strcmp(line, "PORTE") == 0) // porte d'appel tenue par le plugin (COOP_PORTE_PLUGIN=1)
        {
            LoopProbe::EnableGate();
            return;
        }
        if (strncmp(line, "PCALL ", 6) == 0) // appel avec données dans la mémoire du plugin (étape 3b)
        {
            char rep[64];
            if (!LoopProbe::QueueCall(line + 6, rep, sizeof(rep)))
            {
                rep[strcspn(rep, "\n")] = 0;
                SendLine(rep); // rejeté : réponse tout de suite
            }
            return;
        }
        if (line[0] == 'I' && line[1] == 'M' && line[2] == 'G')
        {
            LightLock_Lock(&s_imgLock);
            bool done = s_images.ApplyLine(line);
            LightLock_Unlock(&s_imgLock);
            if (done) return;
        }
        LightLock_Lock(&s_lock);
        std::string notify = ApplyLine(s_state, line, pingSeq, pingSentAt, NowMs());
        std::string key;
        if (!notify.empty())
            key.swap(s_state.noteKey);
        LightLock_Unlock(&s_lock);
        if (notify.empty())
            return;
        // Texte rendu avec la police du jeu et pas trop long : fenêtre du jeu dessinée par Hud ;
        // sinon notification simple de CTRPF.
        // NOTE <clé ligne 1> [<clé ligne 2> [<clé ligne 3>]] : chaque ligne doit être là et tenir en largeur.
        bool fits = !key.empty();
        int nLines = 0;
        for (size_t a = 0; fits && a < key.size(); nLines++)
        {
            size_t b = key.find(' ', a);
            if (b == std::string::npos) b = key.size();
            auto img = GetImage(key.substr(a, b - a));
            fits = img && img->w <= 340;
            a = b + 1;
        }
        if (fits && nLines <= 3 && GetImage("ui:menu_win_lu"))
        {
            // Même message deux fois en moins de 3 s (« Coop XY est prêt » à la connexion) : une seule fenêtre.
            static uint64_t lastAt = 0;
            uint64_t now = NowMs();
            LightLock_Lock(&s_lock);
            if (key != s_state.toast[0] || now - lastAt > 3000)
                PushToast(s_state, key);
            lastAt = now;
            LightLock_Unlock(&s_lock);
        }
        else
            OSD::Notify(notify);
    }

    // Une session : connexion, échanges, jusqu'à la coupure.
    static void RunSession(void)
    {
        int fd = MiniSoc::TcpSocket();
        if (fd < 0) { SetError("socket", fd); return; }

        int r = MiniSoc::Connect(fd, 0x7F000001, s_port);
        static int lastR = 12345;
        if (r != lastR) { COOP_LOG("lien: socket %d connect %d", fd, r); lastR = r; }
        if (r < 0) { COOP_LOG("lien: connexion refusee (%d)", r); SetError("Coop XY absent", 0); MiniSoc::Close(fd); return; }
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
            // 1) lecture non bloquante, jusqu'à vider la socket (images : quelques dizaines de Ko d'un coup)
            bool lost = false;
            for (int rounds = 0; rounds < 256; rounds++)
            {
                char tmp[1024];
                int n = MiniSoc::Recv(fd, tmp, sizeof(tmp));
                if (n == 0) { SetError("Coop XY absent", 0); lost = true; break; }
                if (n < 0 && n != MiniSoc::kEAGAIN) { SetError("recv", n); lost = true; break; }
                if (n <= 0) break;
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
            }
            if (lost) break;

            // 2) ping toutes les secondes (mesure de l'aller-retour local)
            u64 now = NowMs();
            if (now - lastPing >= 1000)
            {
                lastPing = now;
                pingSentAt = now;
                char ping[32];
                snprintf(ping, sizeof(ping), "PING %lu\n", (unsigned long)++pingSeq);
                if (MiniSoc::Send(fd, ping, strlen(ping)) < 0) { SetError("send", 0); break; }
                char probe[160];
                if ((pingSeq % 5) == 0 && LoopProbe::Line(probe, sizeof(probe)))
                    MiniSoc::Send(fd, probe, strlen(probe));
            }

            // 3) file d'envoi (réponses des appels de l'étape 3b, soins refusés par les détours du Soul Link)
            {
                char r[64];
                if (LoopProbe::TakeCallResult(r, sizeof(r)))
                    MiniSoc::Send(fd, r, strlen(r));
            }
            for (u32 ec; SoulGuard::TakeRefused(ec);)
            {
                char r[32];
                snprintf(r, sizeof(r), "SLREFUSED %08lX\n", (unsigned long)ec);
                MiniSoc::Send(fd, r, strlen(r));
            }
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
        LightLock_Init(&s_imgLock);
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
