#include "ImageStore.hpp"
#include <cstdio>
#include <cstdlib>
#include <cstring>

bool Base64Append(const char *s, std::vector<uint8_t> &out)
{
    uint32_t acc = 0;
    int      bits = 0;
    for (; *s && *s != '='; s++)
    {
        char c = *s;
        int  v;
        if (c >= 'A' && c <= 'Z') v = c - 'A';
        else if (c >= 'a' && c <= 'z') v = c - 'a' + 26;
        else if (c >= '0' && c <= '9') v = c - '0' + 52;
        else if (c == '+') v = 62;
        else if (c == '/') v = 63;
        else return false;
        acc = (acc << 6) | (uint32_t)v;
        bits += 6;
        if (bits >= 8)
        {
            bits -= 8;
            out.push_back((uint8_t)(acc >> bits));
        }
    }
    return true;
}

// Lit le mot suivant (clé) de p dans key ; renvoie la suite après l'espace.
static const char *Word(const char *p, std::string &key)
{
    while (*p == ' ') p++;
    const char *e = p;
    while (*e && *e != ' ') e++;
    key.assign(p, e - p);
    while (*e == ' ') e++;
    return e;
}

bool ImageStore::ApplyLine(const char *line)
{
    std::string key;
    if (!strncmp(line, "IMGX", 4) && (line[4] == 0 || line[4] == ' '))
    {
        _pending.clear();
        _done.clear();
        _bytes = 0;
        return true;
    }
    if (!strncmp(line, "IMGD ", 5))
    {
        const char *rest = Word(line + 5, key);
        auto it = _pending.find(key);
        if (it == _pending.end()) return true;
        size_t want = (size_t)it->second.w * it->second.h * 4;
        if (!Base64Append(rest, it->second.data) || it->second.data.size() > want)
            _pending.erase(it); // morceau abîmé : l'image est abandonnée
        return true;
    }
    if (!strncmp(line, "IMGE ", 5))
    {
        Word(line + 5, key);
        auto it = _pending.find(key);
        if (it == _pending.end()) return true;
        Pending p = std::move(it->second);
        _pending.erase(it);
        size_t size = (size_t)p.w * p.h * 4;
        if (p.data.size() != size) return true;
        auto old = _done.find(key);
        size_t freed = old != _done.end() ? old->second->rgba.size() : 0;
        if (_bytes - freed + size > kBudget) return true; // trop d'images : on garde les anciennes
        auto img = std::make_shared<Image>();
        img->w = p.w;
        img->h = p.h;
        img->rgba = std::move(p.data);
        _bytes = _bytes - freed + size;
        _done[key] = img;
        return true;
    }
    if (!strncmp(line, "IMG ", 4))
    {
        const char *rest = Word(line + 4, key);
        char *end;
        long w = strtol(rest, &end, 10);
        long h = strtol(end, &end, 10);
        if (key.empty() || w <= 0 || h <= 0 || w > kMaxSide || h > kMaxSide) return true;
        Pending p{(int)w, (int)h, {}};
        p.data.reserve((size_t)w * h * 4);
        _pending[key] = std::move(p);
        if (_pending.size() > 8) _pending.erase(_pending.begin()); // envois interrompus
        return true;
    }
    return false;
}

std::shared_ptr<const Image> ImageStore::Get(const std::string &key) const
{
    auto it = _done.find(key);
    return it == _done.end() ? nullptr : it->second;
}
