// Tests du menu A et du panneau de lieu (MenuLayout), sans la 3DS.
#include "MenuLayout.hpp"
#include <cstdio>

using namespace MenuLayout;
static int fails = 0;
#define CHECK(c) do { if (!(c)) { std::printf("ECHEC ligne %d : %s\n", __LINE__, #c); fails++; } } while (0)

int main()
{
    // Les boutons tiennent dans l'écran du bas, ne se chevauchent pas et se touchent au centre.
    for (int i = 0; i < kButtons; i++)
    {
        Rect r = Hit(i);
        CHECK(r.x >= 0 && r.y >= 0 && r.x + r.w <= 320 && r.y + r.h <= 240);
        int x, y;
        Center(i, x, y);
        CHECK(ButtonAt(x, y) == i);
        CHECK(ButtonAt(x, y + kLabelDy) == i || i == kBack); // le libellé fait partie du bouton
        for (int j = i + 1; j < kButtons; j++)
        {
            Rect q = Hit(j);
            CHECK(r.x + r.w <= q.x || q.x + q.w <= r.x || r.y + r.h <= q.y || q.y + q.h <= r.y);
        }
        // Les boutons sont sous le bandeau du titre et sous les fiches.
        CHECK(r.y >= kTitle.y + kTitle.h - 2);
    }
    CHECK(ButtonAt(0, 0) == -1 && ButtonAt(160, 40) == -1);
    // Croix : rangée du haut 0 1 2, rangée du bas 3 4 puis retour.
    CHECK(Move(kTeam, 1, 0) == kMessages && Move(kMessages, 1, 0) == kEmotes && Move(kEmotes, 1, 0) == kEmotes);
    CHECK(Move(kTeam, -1, 0) == kTeam && Move(kEmotes, -1, 0) == kMessages);
    CHECK(Move(kTeam, 0, 1) == kTrade && Move(kEmotes, 0, 1) == kSoulLink && Move(kTrade, 0, -1) == kTeam);
    CHECK(Move(kSoulLink, 1, 0) == kBack && Move(kBack, -1, 0) == kSoulLink && Move(kBack, 0, -1) == kEmotes);
    CHECK(Move(-3, 1, 0) == kTeam && Move(42, 0, 0) == kTeam && Move(kTrade, 0, 0) == kTrade);
    // Panneau de lieu : descend, reste, remonte, puis caché.
    CHECK(BannerOffset(0) == -kBannerH);
    CHECK(BannerOffset(kBannerIn / 2) > -kBannerH && BannerOffset(kBannerIn / 2) < 0);
    CHECK(BannerOffset(kBannerIn) == 0 && BannerOffset(kBannerIn + kBannerStay - 1) == 0);
    CHECK(BannerOffset(kBannerIn + kBannerStay + kBannerOut / 2) < 0);
    CHECK(BannerOffset(kBannerIn + kBannerStay + kBannerOut) == -kBannerH && BannerOffset(100000) == -kBannerH);
    if (fails)
        return 1;
    std::printf("plugin : menu A et panneau de lieu (geometrie, navigation) OK\n");
    return 0;
}
