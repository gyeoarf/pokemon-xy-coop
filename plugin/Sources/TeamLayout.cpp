#include "TeamLayout.hpp"

namespace TeamLayout
{
    Rect Card(int slot)
    {
        int col = slot % 2, row = slot / 2;
        // Colonne de droite un peu plus bas, comme dans le jeu.
        return Rect{ 6 + col * 158, 8 + row * 77 + col * 8, kCardW, kCardH };
    }

    int CardAt(int x, int y)
    {
        for (int i = 0; i < 6; i++)
        {
            Rect r = Card(i);
            if (x >= r.x && x < r.x + r.w && y >= r.y && y < r.y + r.h)
                return i;
        }
        return -1;
    }

    int Move(int sel, int dx, int dy, int count)
    {
        if (count <= 0)
            return 0;
        if (sel < 0 || sel >= count)
            return 0;
        int col = sel % 2 + dx, row = sel / 2 + dy;
        if (col < 0 || col > 1 || row < 0 || row > 2)
            return sel;
        int to = row * 2 + col;
        return to < count ? to : sel;
    }

    int HpColor(int hp, int hpMax)
    {
        if (hpMax <= 0 || hp * 2 > hpMax)
            return 0;
        return hp * 5 > hpMax ? 1 : 2;
    }

    int HpWidth(int hp, int hpMax, int full)
    {
        if (hpMax <= 0 || hp <= 0)
            return 0;
        if (hp >= hpMax)
            return full;
        int w = hp * full / hpMax;
        return w < 1 ? 1 : w; // un PV restant reste visible
    }
}
