#include "FbCanvas.hpp"

// Codage d'un pixel, octets dans l'ordre de la mémoire (copie de PrivColor de CTRPluginFramework).
static void Encode(int format, const FbColor &c, uint8_t out[4])
{
    uint16_t h = 0;
    switch (format)
    {
    case kFbRGBA8:
        out[0] = c.a; out[1] = c.b; out[2] = c.g; out[3] = c.r;
        return;
    case kFbBGR8:
        out[0] = c.b; out[1] = c.g; out[2] = c.r;
        return;
    case kFbRGB565:
        h = (uint16_t)(((c.r & 0xF8) << 8) | ((c.g & 0xFC) << 3) | ((c.b & 0xF8) >> 3));
        break;
    case kFbRGB5A1:
        h = (uint16_t)(((c.r & 0xF8) << 8) | ((c.g & 0xF8) << 3) | ((c.b & 0xF8) >> 2) | 1);
        break;
    case kFbRGBA4:
        h = (uint16_t)(((c.r & 0xF0) << 8) | ((c.g & 0xF0) << 4) | (c.b & 0xF0) | 0x0F);
        break;
    }
    out[0] = (uint8_t)h;
    out[1] = (uint8_t)(h >> 8);
}

static FbColor Decode(int format, const uint8_t *p)
{
    FbColor c;
    uint16_t h = (uint16_t)(p[0] | (p[1] << 8));
    switch (format)
    {
    case kFbRGBA8:
        c.a = p[0]; c.b = p[1]; c.g = p[2]; c.r = p[3];
        break;
    case kFbBGR8:
        c.b = p[0]; c.g = p[1]; c.r = p[2];
        break;
    case kFbRGB565:
        c.r = (uint8_t)((h >> 8) & 0xF8); c.g = (uint8_t)((h >> 3) & 0xFC); c.b = (uint8_t)((h << 3) & 0xF8);
        break;
    case kFbRGB5A1:
        c.r = (uint8_t)((h >> 8) & 0xF8); c.g = (uint8_t)((h >> 3) & 0xF8); c.b = (uint8_t)((h << 2) & 0xF8);
        break;
    case kFbRGBA4:
        c.r = (uint8_t)((h >> 8) & 0xF0); c.g = (uint8_t)((h >> 4) & 0xF0); c.b = (uint8_t)(h & 0xF0);
        break;
    }
    return c;
}

static size_t Offset(uint32_t stride, int bpp, int x, int y)
{
    return (size_t)x * stride + (size_t)(239 - y) * bpp;
}

void FbPutDirect(uint8_t *fb, uint32_t stride, int bpp, int format, int x, int y, const FbColor &c)
{
    uint8_t e[4];
    Encode(format, c, e);
    volatile uint8_t *p = fb + Offset(stride, bpp, x, y);
    for (int i = 0; i < bpp; i++)
        p[i] = e[i];
}

FbColor FbGetDirect(const uint8_t *fb, uint32_t stride, int bpp, int format, int x, int y)
{
    const volatile uint8_t *p = fb + Offset(stride, bpp, x, y);
    uint8_t v[4] = {};
    for (int i = 0; i < bpp; i++)
        v[i] = p[i];
    return Decode(format, v);
}

bool FbCanvas::Begin(uint8_t *fb, uint32_t stride, int bpp, int format, int screenW, int x, int y, int w, int h)
{
    _on = false;
    if (!fb || bpp < 2 || bpp > 4 || format < kFbRGBA8 || format > kFbRGBA4 ||
        (reinterpret_cast<uintptr_t>(fb) & 3) != 0 || (stride & 3) != 0 || stride < 240u * (uint32_t)bpp)
        return false;
    if (x < 0) { w += x; x = 0; }
    if (y < 0) { h += y; y = 0; }
    if (x + w > screenW) w = screenW - x;
    if (y + h > 240) h = 240 - y;
    if (w <= 0 || h <= 0 || (size_t)w * h * bpp > kMaxBytes)
        return false;
    _fb = fb;
    _stride = stride;
    _bpp = bpp;
    _format = format;
    _x = x; _y = y; _w = w; _h = h;
    int rel = (240 - y - h) * bpp; // octet du pixel le plus bas (y + h - 1) dans sa colonne
    _lo = rel & ~3;
    _pad = rel - _lo;
    _nw = (_pad + h * bpp + 3) / 4;
    _words.assign((size_t)w * _nw, 0);
    _state.assign((size_t)w * _nw, 0);
    fbReads = fbWrites = 0;
    _on = true;
    return true;
}

void FbCanvas::Load(int c, int k)
{
    uint8_t &st = _state[(size_t)c * _nw + k];
    const volatile uint32_t *src =
        reinterpret_cast<const volatile uint32_t *>(_fb + (size_t)(_x + c) * _stride + _lo + 4 * k);
    uint32_t v = *src;
    fbReads++;
    uint8_t *dst = Col(c) + 4 * k;
    for (int i = 0; i < 4; i++)
        if (!(st & (1 << i)))
            dst[i] = (uint8_t)(v >> (8 * i)); // les octets déjà dessinés restent
    st |= kLoaded;
}

void FbCanvas::Put(int x, int y, const FbColor &c)
{
    uint8_t e[4];
    Encode(_format, c, e);
    int col = x - _x;
    size_t b = Byte(y);
    uint8_t *p = Col(col);
    uint8_t *st = &_state[(size_t)col * _nw];
    for (int i = 0; i < _bpp; i++, b++)
    {
        p[b] = e[i];
        st[b >> 2] |= (uint8_t)(1 << (b & 3));
    }
}

FbColor FbCanvas::Get(int x, int y)
{
    int col = x - _x;
    size_t b = Byte(y);
    uint8_t *st = &_state[(size_t)col * _nw];
    for (int i = 0; i < _bpp; i++)
    {
        size_t k = (b + i) >> 2;
        if (!(st[k] & kLoaded) && !(st[k] & (1 << ((b + i) & 3))))
            Load(col, (int)k);
    }
    return Decode(_format, Col(col) + b);
}

void FbCanvas::Fill(int x, int y, int w, int h, const FbColor &c)
{
    int x1 = x + w, y1 = y + h;
    if (x < _x) x = _x;
    if (y < _y) y = _y;
    if (x1 > _x + _w) x1 = _x + _w;
    if (y1 > _y + _h) y1 = _y + _h;
    for (int i = x; i < x1; i++)
        for (int j = y; j < y1; j++)
            Put(i, j, c);
}

void FbCanvas::End(void)
{
    if (!_on)
        return;
    for (int c = 0; c < _w; c++)
    {
        uint8_t *st = &_state[(size_t)c * _nw];
        const uint32_t *src = &_words[(size_t)c * _nw];
        volatile uint32_t *dst = reinterpret_cast<volatile uint32_t *>(_fb + (size_t)(_x + c) * _stride + _lo);
        for (int k = 0; k < _nw; k++)
        {
            if ((st[k] & 0x0F) == 0)
                continue;
            // Mot à moitié dessiné : ses autres octets sont relus maintenant (un dessin direct à côté de
            // la copie a pu les changer depuis une lecture plus ancienne).
            if ((st[k] & 0x0F) != 0x0F)
                Load(c, k);
            dst[k] = src[k];
            fbWrites++;
        }
    }
    _on = false;
}
