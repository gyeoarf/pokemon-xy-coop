#include "LinkState.hpp"
#include <cstdlib>
#include <cstring>

namespace LocalLink
{
    int TextField(const char *name, size_t len)
    {
        static const char *const names[MonCard::kTexts] = {"nom", "sexe", "n", "niv", "pv", "slash", "pvmax",
            "espece", "nature", "talent", "objet", "att1", "att2", "att3", "att4"};
        for (int k = 0; k < MonCard::kTexts; k++)
            if (strlen(names[k]) == len && !strncmp(names[k], name, len))
                return k;
        return -1;
    }

    int UiTextId(const char *name, size_t len)
    {
        static const char *const names[Snapshot::kUiTexts] = {"titre", "equipe", "messages", "emotes", "echange", "soullink", "ami", "touche", "lieu"};
        for (int k = 0; k < Snapshot::kUiTexts; k++)
            if (strlen(names[k]) == len && !strncmp(names[k], name, len))
                return k;
        return -1;
    }

    std::string ApplyLine(Snapshot &s, const char *line, uint32_t pingSeq, uint64_t pingSentAt, uint64_t now)
    {
        s.linesIn++;
        if (!strncmp(line, "PONG ", 5))
        {
            if ((uint32_t)strtoul(line + 5, nullptr, 10) == pingSeq)
                s.rttMs = (uint32_t)(now - pingSentAt);
        }
        else if (!strncmp(line, "TOP ", 4))
            s.top = line + 4;
        else if (!strncmp(line, "TOPI ", 5))
        {
            std::string a = line + 5, b;
            size_t sp = a.find(' ');
            if (sp != std::string::npos)
            {
                b = a.substr(sp + 1);
                a.resize(sp);
            }
            if (a != s.topLine[0] || b != s.topLine[1])
            {
                s.topLine[0] = a;
                s.topLine[1] = b;
                s.topSeq++;
            }
        }
        else if (!strncmp(line, "UITXT ", 6))
        {
            const char *id = line + 6, *sp = strchr(id, ' ');
            int k = sp ? UiTextId(id, sp - id) : -1;
            if (k >= 0 && sp[1])
                s.uiText[k] = sp + 1;
        }
        else if (!strncmp(line, "BOT ", 4))
            s.bottom = line + 4;
        else if (!strncmp(line, "MARK ", 5))
        {
            if (line[5] == '-')
                s.markVisible = false;
            else
            {
                char *end = nullptr;
                s.markX = (int)strtol(line + 5, &end, 10);
                s.markY = (int)strtol(end, &end, 10);
                while (end && *end == ' ') end++;
                s.markLabel = end ? end : "";
                s.markVisible = true;
            }
        }
        else if (!strncmp(line, "CHAT ", 5))
        {
            s.chat.push_back(line + 5);
            if (s.chat.size() > 6)
                s.chat.erase(s.chat.begin());
        }
        else if (!strncmp(line, "NEAR ", 5))
        {
            s.near = line[5] == '1';
            s.nearName = (s.near && strlen(line) > 7) ? line + 7 : "";
        }
        else if (!strncmp(line, "FTEAM ", 6))
        {
            int n = (int)strtol(line + 6, nullptr, 10);
            s.teamCount = n < 0 ? 0 : (n > 6 ? 6 : n);
            for (auto &t : s.team) t.clear();
            for (auto &c : s.cards) c = MonCard();
        }
        else if (!strncmp(line, "SLL ", 4))
        {
            char *end = nullptr;
            int i = (int)strtol(line + 4, &end, 10);
            if (i >= 0 && i < (int)s.soul.size() && end && *end == ' ')
                s.soul[i] = end + 1;
        }
        else if (!strncmp(line, "SL ", 3))
        {
            int n = (int)strtol(line + 3, nullptr, 10);
            s.soul.assign(n < 0 ? 0 : (n > 24 ? 24 : n), std::string());
        }
        else if (!strncmp(line, "FMONT ", 6))
        {
            // FMONT <i> <champ> <clé> : texte de la carte rendu avec la police du jeu ; après FMOND.
            char *end = nullptr;
            long i = strtol(line + 6, &end, 10);
            const char *f = end && *end == ' ' ? end + 1 : nullptr;
            const char *sp = f ? strchr(f, ' ') : nullptr;
            int k = sp ? TextField(f, sp - f) : -1;
            if (k >= 0 && i >= 0 && i < 6 && s.cards[i].valid && sp[1])
                s.cards[i].text[k] = sp + 1;
        }
        else if (!strncmp(line, "FMONI ", 6))
        {
            // FMONI <i> <clé> : icône du jeu (image IMG) de l'emplacement i ; après FMOND.
            char *end = nullptr;
            long i = strtol(line + 6, &end, 10);
            if (end != line + 6 && *end == ' ' && i >= 0 && i < 6 && s.cards[i].valid)
                s.cards[i].icon = end + 1;
        }
        else if (!strncmp(line, "FMOND ", 6))
        {
            // FMOND <i> <espece> <niveau> <pv> <pvmax> <sexe> <statut> <chroma> <oeuf> <nom>
            const char *p = line + 6;
            char *end = nullptr;
            long v[6];
            bool ok = true;
            for (int k = 0; k < 6 && ok; k++)
            {
                v[k] = strtol(p, &end, 10);
                ok = end != p && *end == ' ';
                p = end + 1;
            }
            const char *st = p, *sp = ok ? strchr(st, ' ') : nullptr;
            int i = ok ? (int)v[0] : -1;
            if (sp && i >= 0 && i < 6)
            {
                long sh = strtol(sp + 1, &end, 10);
                if (end != sp + 1 && *end == ' ')
                {
                    const char *e = end + 1;
                    long egg = strtol(e, &end, 10);
                    if (end != e && *end == ' ')
                    {
                        MonCard &c = s.cards[i];
                        std::string detail = c.detail;
                        c = MonCard();
                        c.valid = true;
                        c.species = (int)v[1]; c.level = (int)v[2]; c.hp = (int)v[3]; c.hpMax = (int)v[4];
                        c.gender = (int)v[5];
                        c.status = std::string(st, sp - st);
                        if (c.status == "-") c.status.clear();
                        c.shiny = sh != 0; c.egg = egg != 0;
                        c.name = end + 1;
                        c.detail = detail;
                    }
                }
            }
        }
        else if (!strncmp(line, "FMONX ", 6))
        {
            char *end = nullptr;
            int i = (int)strtol(line + 6, &end, 10);
            if (i >= 0 && i < 6 && end && end != line + 6 && *end == ' ')
                s.cards[i].detail = end + 1;
        }
        else if (!strncmp(line, "FMON ", 5))
        {
            char *end = nullptr;
            int i = (int)strtol(line + 5, &end, 10);
            if (i >= 0 && i < 6 && end && *end == ' ')
                s.team[i] = end + 1;
        }
        if (!strncmp(line, "NOTE ", 5))
            s.noteKey = line + 5;
        if (!strncmp(line, "NOTIFY ", 7))
            return line + 7;
        return std::string();
    }

    void PushToast(Snapshot &s, const std::string &key)
    {
        for (int i = Snapshot::kToasts - 1; i > 0; i--)
            s.toast[i] = s.toast[i - 1];
        s.toast[0] = key;
        s.toastSeq++;
    }

    std::vector<std::string> WrapPanel(const std::string &src, size_t maxChars, int maxLines)
    {
        std::vector<std::string> lines;
        size_t pos = 0;
        while (pos < src.size() && (int)lines.size() < maxLines)
        {
            size_t sep = src.find(" | ", pos);
            std::string part = src.substr(pos, sep == std::string::npos ? std::string::npos : sep - pos);
            pos = sep == std::string::npos ? src.size() : sep + 3;
            if (!lines.empty() && lines.back().size() + 3 + part.size() <= maxChars)
                lines.back() += " | " + part;
            else
            {
                if (part.size() > maxChars)
                    part.resize(maxChars);
                lines.push_back(part);
            }
        }
        return lines;
    }
}
