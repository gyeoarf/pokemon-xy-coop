// Géométrie et navigation de l'écran d'équipe (plugin/Sources/TeamLayout.cpp), testées sur l'ordinateur.
#include "TeamLayout.hpp"
#include <cstdio>

using namespace TeamLayout;
static int fails = 0;
#define CHECK(c) do { if (!(c)) { std::printf("ECHEC ligne %d : %s\n", __LINE__, #c); fails++; } } while (0)

int main()
{
    // Les 6 cartes tiennent dans l'écran du bas et ne se chevauchent pas.
    for (int i = 0; i < 6; i++)
    {
        Rect r = Card(i);
        CHECK(r.x >= 0 && r.y >= 0 && r.x + r.w <= 320 && r.y + r.h <= 240);
        CHECK(CardAt(r.x + r.w / 2, r.y + r.h / 2) == i);
        for (int j = i + 1; j < 6; j++)
        {
            Rect q = Card(j);
            CHECK(r.x + r.w <= q.x || q.x + q.w <= r.x || r.y + r.h <= q.y || q.y + q.h <= r.y);
        }
    }
    CHECK(CardAt(0, 0) == -1 && CardAt(319, 239) == -1);
    // Navigation dans une équipe de 3 : 0 1 / 2 .
    CHECK(Move(0, 1, 0, 3) == 1 && Move(1, -1, 0, 3) == 0 && Move(0, 0, 1, 3) == 2);
    CHECK(Move(2, 1, 0, 3) == 2);  // case vide à droite : on reste
    CHECK(Move(1, 0, 1, 3) == 1);  // emplacement 3 absent
    CHECK(Move(0, -1, 0, 6) == 0 && Move(5, 0, 1, 6) == 5 && Move(4, 1, 0, 6) == 5);
    CHECK(Move(0, 1, 0, 0) == 0 && Move(9, 1, 0, 2) == 0);
    // Barre de PV
    CHECK(HpColor(21, 21) == 0 && HpColor(10, 21) == 1 && HpColor(4, 21) == 2 && HpColor(0, 21) == 2);
    CHECK(HpWidth(21, 21, 92) == 92 && HpWidth(0, 21, 92) == 0 && HpWidth(1, 300, 92) == 1 && HpWidth(5, 0, 92) == 0);
    if (fails)
        return 1;
    std::printf("plugin : ecran d'equipe (geometrie, navigation) OK\n");
    return 0;
}
