#include "GameUi.hpp"
#include "LocalLink.hpp"
#include <CTRPluginFramework.hpp>

using namespace CTRPluginFramework;

namespace GameUi
{
    std::shared_ptr<const Image> Ui(const char *name)
    {
        return LocalLink::GetImage(std::string("ui:") + name);
    }

    void Blit(const Screen &s, const Image &img, int x, int y, int w, int h, int alpha, const Color *tint,
              bool flipX, bool flipY)
    {
        if (w <= 0 || h <= 0 || img.w <= 0 || img.h <= 0)
            return;
        const int maxX = s.IsTop ? 400 : 320, maxY = 240;
        for (int dy = 0; dy < h; dy++)
        {
            int py = y + dy;
            if (py < 0 || py >= maxY)
                continue;
            int sy = dy * img.h / h;
            if (flipY)
                sy = img.h - 1 - sy;
            for (int dx = 0; dx < w; dx++)
            {
                int px = x + dx;
                if (px < 0 || px >= maxX)
                    continue;
                int sx = dx * img.w / w;
                if (flipX)
                    sx = img.w - 1 - sx;
                const uint8_t *p = img.At(sx, sy);
                int a = p[3] * alpha / 255;
                if (a == 0)
                    continue;
                int r = p[0], g = p[1], b = p[2];
                if (tint)
                {
                    r = r * tint->r / 255;
                    g = g * tint->g / 255;
                    b = b * tint->b / 255;
                }
                if (a < 255)
                {
                    Color bg;
                    s.ReadPixel(px, py, bg);
                    r = (r * a + bg.r * (255 - a)) / 255;
                    g = (g * a + bg.g * (255 - a)) / 255;
                    b = (b * a + bg.b * (255 - a)) / 255;
                }
                s.DrawPixel(px, py, Color(r, g, b));
            }
        }
    }

    // Morceau (sx, sy, sw, sh) de img copié dans (x, y, w, h), étiré, miroirs possibles.
    static void Part(const Screen &s, const Image &img, int sx, int sy, int sw, int sh, int x, int y, int w, int h,
                     bool flipX, bool flipY)
    {
        if (w <= 0 || h <= 0 || sw <= 0 || sh <= 0)
            return;
        Image sub;
        sub.w = sw;
        sub.h = sh;
        sub.rgba.resize((size_t)sw * sh * 4);
        for (int j = 0; j < sh; j++)
            for (int i = 0; i < sw; i++)
            {
                const uint8_t *p = img.At(sx + i, sy + j);
                uint8_t *q = &sub.rgba[((size_t)j * sw + i) * 4];
                q[0] = p[0]; q[1] = p[1]; q[2] = p[2]; q[3] = p[3];
            }
        Blit(s, sub, x, y, w, h, 255, nullptr, flipX, flipY);
    }

    void Frame(const Screen &s, const Image &lt, const Image *ld, int x, int y, int w, int h, const Image *c,
               int corner)
    {
        const Image &bl = ld ? *ld : lt;
        bool blFlip = ld == nullptr; // sans coin bas-gauche : miroir vertical du coin haut-gauche
        int cw = corner > 0 ? corner : lt.w, ch = corner > 0 ? corner : lt.h;
        if (w < 2 * cw || h < 2 * ch)
            return;
        // Intérieur : pixel intérieur du coin (dernier pixel en bas à droite).
        const uint8_t *in = lt.At(lt.w - 1, lt.h - 1);
        if (c)
            Blit(s, *c, x + cw, y + ch, w - 2 * cw, h - 2 * ch);
        else if (in[3] > 0)
            for (int j = y + ch; j < y + h - ch; j++)
                for (int i = x + cw; i < x + w - cw; i++)
                    s.DrawPixel(i, j, Color(in[0], in[1], in[2]));
        // Coins.
        Blit(s, lt, x, y, cw, ch);
        Blit(s, lt, x + w - cw, y, cw, ch, 255, nullptr, true, false);
        Blit(s, bl, x, y + h - ch, cw, ch, 255, nullptr, false, blFlip);
        Blit(s, bl, x + w - cw, y + h - ch, cw, ch, 255, nullptr, true, blFlip);
        // Bords : dernière colonne du coin étirée en largeur, dernière rangée étirée en hauteur.
        Part(s, lt, lt.w - 1, 0, 1, lt.h, x + cw, y, w - 2 * cw, ch, false, false);
        Part(s, bl, bl.w - 1, 0, 1, bl.h, x + cw, y + h - ch, w - 2 * cw, ch, false, blFlip);
        Part(s, lt, 0, lt.h - 1, lt.w, 1, x, y + ch, cw, h - 2 * ch, false, false);
        Part(s, lt, 0, lt.h - 1, lt.w, 1, x + w - cw, y + ch, cw, h - 2 * ch, true, false);
    }

    int Text(const Screen &s, const std::string &key, int x, int y, int align, const Color *tint, int alpha)
    {
        if (key.empty())
            return 0;
        auto img = LocalLink::GetImage(key);
        if (!img)
            return 0;
        Blit(s, *img, align == 1 ? x - img->w / 2 : x, y - img->h / 2, img->w, img->h, alpha, tint);
        return img->w;
    }

    int TextWidth(const std::string &key)
    {
        if (key.empty())
            return 0;
        auto img = LocalLink::GetImage(key);
        return img ? img->w : 0;
    }

    void RoundRect(const Screen &s, int x, int y, int w, int h, int r, const Color &c)
    {
        if (2 * r > w) r = w / 2;
        if (2 * r > h) r = h / 2;
        s.DrawRect(x + r, y, w - 2 * r, h, c);
        s.DrawRect(x, y + r, r, h - 2 * r, c);
        s.DrawRect(x + w - r, y + r, r, h - 2 * r, c);
        for (int dy = 0; dy < r; dy++)
            for (int dx = 0; dx < r; dx++)
            {
                int ex = r - dx - 1, ey = r - dy - 1; // distance au centre du coin
                if (ex * ex + ey * ey > r * r)
                    continue;
                s.DrawPixel(x + dx, y + dy, c);
                s.DrawPixel(x + w - 1 - dx, y + dy, c);
                s.DrawPixel(x + dx, y + h - 1 - dy, c);
                s.DrawPixel(x + w - 1 - dx, y + h - 1 - dy, c);
            }
    }
}
