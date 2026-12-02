// Tests sur l'ordinateur de FbCanvas : dessiner dans la copie puis recopier donne exactement les mêmes
// octets que le dessin direct pixel par pixel, pour les cinq formats d'écran, et touche l'écran bien
// moins souvent.
#include "FbCanvas.hpp"
#include <cstdio>
#include <cstring>
#include <random>
#include <vector>

static int fails = 0;
#define CHECK(c) do { if (!(c)) { printf("ÉCHEC %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while (0)

static const int kBpp[5] = {4, 3, 2, 2, 2};

// Un dessin : rectangle d'images semi-transparentes, comme GameUi::Blit (lire le fond, mélanger, écrire).
struct Op { int x, y; FbColor c; int a; };

static FbColor Blend(const FbColor &src, int a, const FbColor &bg)
{
    FbColor o;
    o.r = (uint8_t)((src.r * a + bg.r * (255 - a)) / 255);
    o.g = (uint8_t)((src.g * a + bg.g * (255 - a)) / 255);
    o.b = (uint8_t)((src.b * a + bg.b * (255 - a)) / 255);
    o.a = 255;
    return o;
}

// Dessin direct (comme avant) et dessin par la copie (comme GameUi maintenant : hors de la copie, direct).
static void Direct(uint8_t *fb, uint32_t stride, int bpp, int fmt, const std::vector<Op> &ops)
{
    for (const Op &o : ops)
    {
        if (o.a == 255)
            FbPutDirect(fb, stride, bpp, fmt, o.x, o.y, o.c);
        else
            FbPutDirect(fb, stride, bpp, fmt, o.x, o.y, Blend(o.c, o.a, FbGetDirect(fb, stride, bpp, fmt, o.x, o.y)));
    }
}

static void Canvas(FbCanvas &cv, uint8_t *fb, uint32_t stride, int bpp, int fmt, const std::vector<Op> &ops)
{
    for (const Op &o : ops)
    {
        if (cv.Contains(o.x, o.y))
        {
            if (o.a == 255)
                cv.Put(o.x, o.y, o.c);
            else
                cv.Put(o.x, o.y, Blend(o.c, o.a, cv.Get(o.x, o.y)));
        }
        else if (o.a == 255)
            FbPutDirect(fb, stride, bpp, fmt, o.x, o.y, o.c);
        else
            FbPutDirect(fb, stride, bpp, fmt, o.x, o.y, Blend(o.c, o.a, FbGetDirect(fb, stride, bpp, fmt, o.x, o.y)));
    }
}

int main()
{
    std::mt19937 rng(1234);
    auto rnd = [&](int n) { return (int)(rng() % (uint32_t)n); };

    for (int fmt = 0; fmt < 5; fmt++)
    {
        int bpp = kBpp[fmt];
        for (int screenW : {400, 320})
        {
            // Avec et sans écart en fin de colonne (rowsize > 240), comme GetFramebuffer le prévoit.
            for (uint32_t rows : {240u, 256u})
            {
                uint32_t stride = rows * bpp;
                std::vector<uint32_t> store((size_t)stride * screenW / 4 + 1);
                uint8_t *fb = reinterpret_cast<uint8_t *>(store.data());
                for (int round = 0; round < 60; round++)
                {
                    size_t size = (size_t)stride * screenW;
                    std::vector<uint8_t> start(size);
                    for (auto &b : start) b = (uint8_t)rnd(256);
                    int x = rnd(screenW + 40) - 20, y = rnd(260) - 10, w = rnd(200) + 1, h = rnd(80) + 1;
                    std::vector<Op> ops;
                    int n = rnd(3000) + 1;
                    for (int i = 0; i < n; i++)
                    {
                        Op o;
                        // Surtout dans le rectangle, un peu autour (texte qui déborde), dans l'écran.
                        o.x = x + rnd(w + 8) - 4;
                        o.y = y + rnd(h + 8) - 4;
                        if (o.x < 0 || o.y < 0 || o.x >= screenW || o.y >= 240)
                            continue;
                        o.c.r = (uint8_t)rnd(256); o.c.g = (uint8_t)rnd(256); o.c.b = (uint8_t)rnd(256);
                        o.c.a = 255;
                        int k = rnd(4);
                        o.a = k == 0 ? 255 : k == 1 ? rnd(256) : k == 2 ? 255 : 128;
                        ops.push_back(o);
                    }
                    std::vector<uint8_t> want(start);
                    Direct(want.data(), stride, bpp, fmt, ops);

                    std::memcpy(fb, start.data(), size);
                    FbCanvas cv;
                    bool on = cv.Begin(fb, stride, bpp, fmt, screenW, x, y, w, h);
                    Canvas(cv, fb, stride, bpp, fmt, ops);
                    cv.End();
                    CHECK(!cv.Active());
                    if (std::memcmp(fb, want.data(), size) != 0)
                    {
                        printf("  format %d, écran %d, rangées %u, rect (%d,%d,%d,%d) ouvert=%d\n", fmt, screenW, rows,
                               x, y, w, h, on);
                        CHECK(false);
                    }
                }
            }
        }
    }

    // Fill : identique à des Put un par un ; coupé à la copie.
    {
        const int bpp = 3, fmt = kFbBGR8, screenW = 400;
        const uint32_t stride = 240 * bpp;
        std::vector<uint32_t> store(stride * screenW / 4);
        uint8_t *fb = reinterpret_cast<uint8_t *>(store.data());
        std::vector<uint8_t> want(stride * screenW, 7);
        std::memcpy(fb, want.data(), want.size());
        FbColor c; c.r = 10; c.g = 20; c.b = 30;
        for (int i = 100; i < 150; i++)
            for (int j = 50; j < 70; j++)
                FbPutDirect(want.data(), stride, bpp, fmt, i, j, c);
        FbCanvas cv;
        CHECK(cv.Begin(fb, stride, bpp, fmt, screenW, 100, 50, 50, 20));
        cv.Fill(90, 40, 100, 100, c);
        cv.End();
        CHECK(std::memcmp(fb, want.data(), want.size()) == 0);
    }

    // Moins d'accès à l'écran : fenêtre de notification 200 x 32 (fond opaque, coins semi-transparents)
    // sur l'écran du haut. Avant : 3 écritures d'octet par pixel, plus 3 lectures par pixel mélangé.
    {
        const int bpp = 3, fmt = kFbBGR8, screenW = 400, X = 196, Y = 170, W = 200, H = 32;
        const uint32_t stride = 240 * bpp;
        std::vector<uint32_t> store(stride * screenW / 4);
        uint8_t *fb = reinterpret_cast<uint8_t *>(store.data());
        FbCanvas cv;
        CHECK(cv.Begin(fb, stride, bpp, fmt, screenW, X, Y, W, H));
        long before = 0;
        for (int i = X; i < X + W; i++)
            for (int j = Y; j < Y + H; j++)
            {
                bool corner = (i - X < 4 || X + W - 1 - i < 4) && (j - Y < 4 || Y + H - 1 - j < 4);
                FbColor c; c.r = 248; c.g = 248; c.b = 248;
                if (corner)
                {
                    cv.Put(i, j, Blend(c, 100, cv.Get(i, j)));
                    before += 3;
                }
                else
                    cv.Put(i, j, c);
                before += 3;
            }
        cv.End();
        long after = (long)cv.fbReads + cv.fbWrites;
        printf("notification 200 x 32 : %ld accès avant, %ld maintenant\n", before, after);
        CHECK(after * 3 < before);
    }

    // Rectangle hors de l'écran ou image mal alignée : rien d'ouvert.
    {
        std::vector<uint32_t> store(240 * 400);
        uint8_t *fb = reinterpret_cast<uint8_t *>(store.data());
        FbCanvas cv;
        CHECK(!cv.Begin(fb, 720, 3, kFbBGR8, 400, 400, 0, 10, 10));
        CHECK(!cv.Begin(fb, 720, 3, kFbBGR8, 400, 0, -20, 10, 10));
        CHECK(!cv.Begin(fb + 1, 720, 3, kFbBGR8, 400, 0, 0, 10, 10));
        CHECK(!cv.Begin(fb, 722, 3, kFbBGR8, 400, 0, 0, 10, 10));
        CHECK(!cv.Begin(fb, 720, 3, kFbBGR8, 400, 0, 0, 400, 240)); // trop grand : dessin direct
        CHECK(!cv.Active());
        cv.End(); // sans effet
    }

    if (fails)
    {
        printf("%d échec(s)\n", fails);
        return 1;
    }
    printf("canvas_test : OK\n");
    return 0;
}
