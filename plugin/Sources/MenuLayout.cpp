#include "MenuLayout.hpp"

namespace MenuLayout
{
    // Centres dans le repère du jeu : (-105, 10), (0, 10), (105, 10), (-55, -65), (55, -65) ; retour
    // return_pss 30 x 30 en bas à droite.
    static const int kCx[kButtons] = {55, 160, 265, 105, 215, 288};
    static const int kCy[kButtons] = {110, 110, 110, 185, 185, 218};

    void Center(int b, int &x, int &y)
    {
        if (b < 0 || b >= kButtons)
            b = 0;
        x = kCx[b];
        y = kCy[b];
    }

    Rect Hit(int b)
    {
        int x, y;
        Center(b, x, y);
        if (b == kBack)
            return Rect{x - 17, y - 17, 34, 34};
        return Rect{x - kBase / 2, y - kBase / 2, kBase, kBase / 2 + kLabelDy + 8};
    }

    int ButtonAt(int x, int y)
    {
        for (int b = 0; b < kButtons; b++)
        {
            Rect r = Hit(b);
            if (x >= r.x && x < r.x + r.w && y >= r.y && y < r.y + r.h)
                return b;
        }
        return -1;
    }

    int Move(int sel, int dx, int dy)
    {
        if (sel < 0 || sel >= kButtons)
            return kTeam;
        if (dx)
        {
            static const int right[kButtons] = {kMessages, kEmotes, kEmotes, kSoulLink, kBack, kBack};
            static const int left[kButtons] = {kTeam, kTeam, kMessages, kTrade, kTrade, kSoulLink};
            return dx > 0 ? right[sel] : left[sel];
        }
        if (dy)
        {
            static const int down[kButtons] = {kTrade, kTrade, kSoulLink, kTrade, kSoulLink, kBack};
            static const int up[kButtons] = {kTeam, kMessages, kEmotes, kTeam, kEmotes, kEmotes};
            return dy > 0 ? down[sel] : up[sel];
        }
        return sel;
    }

    int BannerOffset(unsigned t)
    {
        if (t < (unsigned)kBannerIn)
            return -kBannerH + (int)(t * kBannerH / kBannerIn);
        t -= kBannerIn;
        if (t < (unsigned)kBannerStay)
            return 0;
        t -= kBannerStay;
        if (t < (unsigned)kBannerOut)
            return -(int)(t * kBannerH / kBannerOut);
        return -kBannerH;
    }
}
