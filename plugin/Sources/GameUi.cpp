#include "GameUi.hpp"
#include "FbCanvas.hpp"
#include "LocalLink.hpp"
#include <CTRPluginFramework.hpp>

using namespace CTRPluginFramework;

namespace GameUi
{
    // Copie locale ouverte par Begin (une à la fois, sur un écran) : voir FbCanvas.hpp.
    static FbCanvas s_cv;
    static bool     s_cvTop = false;

    bool Begin(const Screen &s, int x, int y, int w, int h)
    {
        static const int kBpp[5] = {4, 3, 2, 2, 2};
        End();
        int fmt = (int)s.Format & 7; // CTRPluginFramework garde aussi les bits hauts du registre
        if (fmt > 4 || (int)s.BytesPerPixel != kBpp[fmt])
            return false;
        s_cvTop = s.IsTop;
        return s_cv.Begin(reinterpret_cast<uint8_t *>(s.LeftFramebuffer), s.Stride, kBpp[fmt], fmt, s.IsTop ? 400 : 320,
                          x, y, w, h);
    }

    void End(void)
    {
        s_cv.End();
    }

    static inline bool InCanvas(const Screen &s, int x, int y)
    {
        return s.IsTop == s_cvTop && s_cv.Contains(x, y);
    }

    static inline void Put(const Screen &s, int x, int y, const Color &c)
    {
        if (InCanvas(s, x, y))
        {
            FbColor f;
            f.r = c.r; f.g = c.g; f.b = c.b; f.a = c.a;
            s_cv.Put(x, y, f);
        }
        else
            s.DrawPixel(x, y, c);
    }

    static inline Color Get(const Screen &s, int x, int y)
    {
        if (InCanvas(s, x, y))
        {
            FbColor f = s_cv.Get(x, y);
            return Color(f.r, f.g, f.b);
        }
        Color c;
        s.ReadPixel(x, y, c);
        return c;
    }

    void FillRect(const Screen &s, int x, int y, int w, int h, const Color &c)
    {
        if (w <= 0 || h <= 0)
            return;
        bool in0 = InCanvas(s, x, y), in1 = InCanvas(s, x + w - 1, y + h - 1);
        if (!s_cv.Active() || s.IsTop != s_cvTop)
            s.DrawRect(x, y, w, h, c);
        else if (in0 && in1)
        {
            FbColor f;
            f.r = c.r; f.g = c.g; f.b = c.b; f.a = c.a;
            s_cv.Fill(x, y, w, h, f);
        }
        else // à cheval sur le bord de la copie : pixel par pixel
        {
            const int maxX = s.IsTop ? 400 : 320;
            for (int i = x < 0 ? 0 : x; i < x + w && i < maxX; i++)
                for (int j = y < 0 ? 0 : y; j < y + h && j < 240; j++)
                    Put(s, i, j, c);
        }
    }

    std::shared_ptr<const Image> Ui(const char *name)
    {
        return LocalLink::GetImage(std::string("ui:") + name);
    }

    // Morceau (sx, sy, sw, sh) de img copié dans (x, y, w, h) : agrandi au plus proche, transparence,
    // opacité globale, teinte et miroirs (dans le morceau).
    static void BlitPart(const Screen &s, const Image &img, int sx0, int sy0, int sw, int sh, int x, int y, int w,
                         int h, int alpha, const Color *tint, bool flipX, bool flipY)
    {
        if (w <= 0 || h <= 0 || sw <= 0 || sh <= 0)
            return;
        const int maxX = s.IsTop ? 400 : 320, maxY = 240;
        for (int dy = 0; dy < h; dy++)
        {
            int py = y + dy;
            if (py < 0 || py >= maxY)
                continue;
            int sy = dy * sh / h;
            if (flipY)
                sy = sh - 1 - sy;
            for (int dx = 0; dx < w; dx++)
            {
                int px = x + dx;
                if (px < 0 || px >= maxX)
                    continue;
                int sx = dx * sw / w;
                if (flipX)
                    sx = sw - 1 - sx;
                const uint8_t *p = img.At(sx0 + sx, sy0 + sy);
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
                    Color bg = Get(s, px, py);
                    r = (r * a + bg.r * (255 - a)) / 255;
                    g = (g * a + bg.g * (255 - a)) / 255;
                    b = (b * a + bg.b * (255 - a)) / 255;
                }
                Put(s, px, py, Color(r, g, b));
            }
        }
    }

    void Blit(const Screen &s, const Image &img, int x, int y, int w, int h, int alpha, const Color *tint,
              bool flipX, bool flipY)
    {
        if (img.w <= 0 || img.h <= 0)
            return;
        BlitPart(s, img, 0, 0, img.w, img.h, x, y, w, h, alpha, tint, flipX, flipY);
    }

    // Morceau (sx, sy, sw, sh) de img copié dans (x, y, w, h), étiré, miroirs possibles.
    static void Part(const Screen &s, const Image &img, int sx, int sy, int sw, int sh, int x, int y, int w, int h,
                     bool flipX, bool flipY)
    {
        BlitPart(s, img, sx, sy, sw, sh, x, y, w, h, 255, nullptr, flipX, flipY);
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
            FillRect(s, x + cw, y + ch, w - 2 * cw, h - 2 * ch, Color(in[0], in[1], in[2]));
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
        FillRect(s, x + r, y, w - 2 * r, h, c);
        FillRect(s, x, y + r, r, h - 2 * r, c);
        FillRect(s, x + w - r, y + r, r, h - 2 * r, c);
        for (int dy = 0; dy < r; dy++)
            for (int dx = 0; dx < r; dx++)
            {
                int ex = r - dx - 1, ey = r - dy - 1; // distance au centre du coin
                if (ex * ex + ey * ey > r * r)
                    continue;
                Put(s, x + dx, y + dy, c);
                Put(s, x + w - 1 - dx, y + dy, c);
                Put(s, x + dx, y + h - 1 - dy, c);
                Put(s, x + w - 1 - dx, y + h - 1 - dy, c);
            }
    }
}
