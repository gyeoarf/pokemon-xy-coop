// Menu A devant l'ami, au style du jeu : modèle du menu d'un joueur du PSS (selectmenu_lower.bclyt),
// avec ses images (socles et icônes des boutons, coins des fenêtres, halo, flèche de retour)
// et des libellés rendus avec la police du jeu par le compagnon (UITXT). Sans ces images (jeu non
// donné au compagnon), dessin de repli aux mêmes places avec la police du plugin.
#include "FriendMenu.hpp"
#include "GameUi.hpp"
#include "Hud.hpp"
#include "LocalLink.hpp"
#include "MenuLayout.hpp"
#include <CTRPluginFramework.hpp>

using namespace CTRPluginFramework;
using GameUi::Ui;

namespace FriendMenu
{
    // Couleurs des sommets et des textes de selectmenu_lower.bclyt (relevées dans X 1.0 le 30/11).
    static const Color kBgTop(0xFF, 0xDC, 0x5C), kBgBottom(0xFF, 0xD2, 0x4B); // fond « h »
    static const Color kVeil(0xF8, 0xB1, 0x2F);                               // voile « z »
    static const Color kBanner(0xE1, 0x87, 0x00);                             // bandeau « 2w »
    static const Color kTitleText(0x00, 0x32, 0x64), kBlack(0, 0, 0);
    // Repli sans les images du jeu.
    static const Color kWindow(248, 248, 248), kWindowEdge(120, 120, 120), kBaseFill(255, 244, 214);
    static const Color kSelFill(255, 255, 255);

    static const char *const kIcon[MenuLayout::kButtons] = {
        "pss_profile_icon", "pss_commu_icon", "pss_promo_icon", "pss_koukan_icon", "pss_taisen_icon", "return_pss"};
    static const int kLabel[MenuLayout::kButtons] = {
        LocalLink::Snapshot::kTeam, LocalLink::Snapshot::kMessages, LocalLink::Snapshot::kEmotes,
        LocalLink::Snapshot::kTrade, LocalLink::Snapshot::kSoulLink, -1};
    static const char *const kFallback[MenuLayout::kButtons] = {
        "Equipe", "Messages", "Emotes", "Echanges", "Soul Link", "Retour"};

    static void Window(const Screen &s, const MenuLayout::Rect &r)
    {
        // wnd1 : coins button_lt (haut) et button_ld (bas), retournés à droite, intérieur button_c étiré.
        auto lt = Ui("button_lt"), ld = Ui("button_ld"), c = Ui("button_c");
        if (lt)
            GameUi::Frame(s, *lt, ld.get(), r.x, r.y, r.w, r.h, c.get());
        else
        {
            GameUi::RoundRect(s, r.x, r.y, r.w, r.h, 8, kWindowEdge);
            GameUi::RoundRect(s, r.x + 2, r.y + 2, r.w - 4, r.h - 4, 6, kWindow);
        }
    }

    // Anneau plein entre les rayons r0 et r1.
    static void Ring(const Screen &s, int cx, int cy, int r0, int r1, const Color &c)
    {
        for (int dy = -r1; dy <= r1; dy++)
            for (int dx = -r1; dx <= r1; dx++)
            {
                int d = dx * dx + dy * dy;
                if (d >= r0 * r0 && d <= r1 * r1)
                    s.DrawPixel(cx + dx, cy + dy, c);
            }
    }

    static void Background(const Screen &s)
    {
        // pss_bg est une image 1 x 1 blanche colorée par les sommets : dégradé vertical jaune.
        for (int y = 0; y < 240; y++)
        {
            int r = kBgTop.r + (kBgBottom.r - kBgTop.r) * y / 239;
            int g = kBgTop.g + (kBgBottom.g - kBgTop.g) * y / 239;
            int b = kBgTop.b + (kBgBottom.b - kBgTop.b) * y / 239;
            s.DrawRect(0, y, 320, 1, Color(r, g, b));
        }
        // Voile « z » 290 x 70 en (-15, -85) : orange, opaque (200) seulement au sommet bas-gauche.
        const int vx = 0, vy = 170, vw = 290, vh = 70;
        for (int j = 0; j < vh; j++)
            for (int i = 0; i < vw; i++)
            {
                int a = 200 * (vw - 1 - i) * j / ((vw - 1) * (vh - 1));
                if (a <= 2)
                    continue;
                Color bg;
                s.ReadPixel(vx + i, vy + j, bg);
                s.DrawPixel(vx + i, vy + j, Color((kVeil.r * a + bg.r * (255 - a)) / 255,
                                                  (kVeil.g * a + bg.g * (255 - a)) / 255,
                                                  (kVeil.b * a + bg.b * (255 - a)) / 255));
            }
    }

    static void Card(const Screen &s, const LocalLink::Snapshot &st)
    {
        Window(s, MenuLayout::kCard);
        const MenuLayout::Rect &f = MenuLayout::kFace;
        // À la place du visage (face1 est toujours l'héroïne) : icône du premier Pokémon de l'ami.
        const LocalLink::MonCard &lead = st.cards[0];
        if (auto icon = lead.valid && !lead.icon.empty() ? LocalLink::GetImage(lead.icon) : nullptr)
            GameUi::Blit(s, *icon, f.x, f.y + (f.h - 30) / 2, 40, 30);
        if (!GameUi::Text(s, st.uiText[LocalLink::Snapshot::kFriend], MenuLayout::kNameX, MenuLayout::kNameY, 0, &kBlack))
            s.Draw(st.nearName.empty() ? "Votre ami" : st.nearName, MenuLayout::kNameX, MenuLayout::kNameY - 5, kBlack,
                   Color(0, 0, 0, 0));

        // Fenêtre de droite : icône 20 x 20 en (-40, 0), texte blanc centré dans une boîte de 80 :
        // le lieu de l'ami s'il tient (sinon rien).
        const MenuLayout::Rect &r = MenuLayout::kSide;
        Window(s, r);
        int cx = r.x + r.w / 2, cy = r.y + r.h / 2;
        if (auto ic = Ui("pss_commu_icon"))
            GameUi::Blit(s, *ic, cx - 40 - 10, cy - 10, 20, 20);
        // Texte court du compagnon (« Même carte », « En ligne » ou le lieu), 15 px, noir pour rester
        // lisible sur l'intérieur clair ; réduit seulement s'il dépasse la fenêtre.
        const std::string &key = st.uiText[LocalLink::Snapshot::kWhere];
        if (auto img = key.empty() ? nullptr : LocalLink::GetImage(key))
        {
            int w = img->w, h = img->h, room = r.w - 40;
            if (w > room)
            {
                h = h * room / w;
                w = room;
            }
            GameUi::Blit(s, *img, cx + 12 - w / 2, cy - h / 2, w, h, 255, &kBlack);
        }
    }

    static void Title(const Screen &s, const LocalLink::Snapshot &st)
    {
        // Bandeau « 2w » orange, et « 2k » par-dessus : fines rayures diagonales blanches à 20 %.
        const MenuLayout::Rect &t = MenuLayout::kTitle;
        s.DrawRect(t.x, t.y, t.w, t.h, kBanner);
        static const Color kStripe((0xE1 * 205 + 255 * 50) / 255, (0x87 * 205 + 255 * 50) / 255, (0x00 * 205 + 255 * 50) / 255);
        for (int j = 0; j < t.h; j++)
            for (int i = 0; i < t.w; i++)
                if (((i + j) & 7) < 2)
                    s.DrawPixel(t.x + i, t.y + j, kStripe);
        if (!GameUi::Text(s, st.uiText[LocalLink::Snapshot::kTitle], 160, t.y + t.h / 2, 1, &kTitleText))
            s.Draw("Que voulez-vous faire ?", 160 - 23 * 3, t.y + 6, kTitleText, Color(0, 0, 0, 0));
    }

    static void Button(const Screen &s, const LocalLink::Snapshot &st, int b, bool selected)
    {
        int cx, cy;
        MenuLayout::Center(b, cx, cy);
        if (b == MenuLayout::kBack)
        {
            if (auto back = Ui("return_pss"))
                GameUi::Blit(s, *back, cx - 15, cy - 15, 30, 30);
            else
            {
                GameUi::RoundRect(s, cx - 15, cy - 15, 30, 30, 8, kWindow);
                s.Draw("B", cx - 3, cy - 5, kBlack, Color(0, 0, 0, 0));
            }
            if (selected)
                s.DrawRect(cx - 17, cy - 17, 34, 34, kSelFill, false);
            return;
        }
        const int half = MenuLayout::kBase / 2;
        if (selected && !Ui("icon_efect"))
            GameUi::RoundRect(s, cx - half - 3, cy - half - 3, MenuLayout::kBase + 6, MenuLayout::kBase + 6, 14, kSelFill);
        if (auto base = Ui("pss_icon_base"))
            GameUi::Blit(s, *base, cx - half, cy - half, MenuLayout::kBase, MenuLayout::kBase);
        else
            GameUi::RoundRect(s, cx - half, cy - half, MenuLayout::kBase, MenuLayout::kBase, 12, kBaseFill);
        const int ih = MenuLayout::kIcon / 2;
        if (auto icon = Ui(kIcon[b]))
            GameUi::Blit(s, *icon, cx - ih, cy - ih, MenuLayout::kIcon, MenuLayout::kIcon);
        // icon_efect : halo de sélection, 40 x 40 centré sur l'icône (le jeu le fait pulser ; ici fixe),
        // et un anneau blanc épais autour du socle pour qu'on voie le bouton choisi sur le fond jaune.
        if (selected)
        {
            if (auto halo = Ui("icon_efect"))
                GameUi::Blit(s, *halo, cx - ih, cy - ih, MenuLayout::kIcon, MenuLayout::kIcon);
            Ring(s, cx, cy, half + 1, half + 4, kSelFill);
        }
        // Libellé : boîte 100 x 30 en (0, -35), texte noir 15 px centré en haut de la boîte.
        int top = cy + MenuLayout::kLabelDy - 15;
        const std::string &label = st.uiText[kLabel[b]];
        auto key = label.empty() ? nullptr : LocalLink::GetImage(label);
        if (key)
            GameUi::Text(s, label, cx, top + key->h / 2, 1, &kBlack);
        else
        {
            int w = 0;
            while (kFallback[b][w]) w++;
            s.Draw(kFallback[b], cx - w * 3, top, kBlack, Color(0, 0, 0, 0));
        }
    }

    static void Draw(const Screen &s, const LocalLink::Snapshot &st, int sel)
    {
        Background(s);
        Card(s, st);
        Title(s, st);
        for (int b = 0; b < MenuLayout::kButtons; b++)
            Button(s, st, b, b == sel);
    }

    int Show(void)
    {
        bool wasPaused = Process::IsPaused();
        if (!wasPaused)
            Process::Pause(false);
        Hud::suspended = true;
        int sel = MenuLayout::kTeam, dirty = 2, chosen = -1, touched = -1;
        std::string lastSig;
        // Laisser relâcher la touche qui a ouvert le menu.
        for (int i = 0; i < 30; i++)
        {
            Controller::Update();
            if (!Controller::GetKeysDown())
                break;
            Sleep(Milliseconds(16));
        }
        for (;;)
        {
            Controller::Update();
            if (Controller::IsKeyPressed(Key::B) || Controller::IsKeyPressed(Key::Start))
                break;
            if (Controller::IsKeyPressed(Key::A))
            {
                chosen = sel;
                break;
            }
            if (Controller::IsKeyPressed(Key::DPadLeft))  sel = MenuLayout::Move(sel, -1, 0);
            if (Controller::IsKeyPressed(Key::DPadRight)) sel = MenuLayout::Move(sel, 1, 0);
            if (Controller::IsKeyPressed(Key::DPadUp))    sel = MenuLayout::Move(sel, 0, -1);
            if (Controller::IsKeyPressed(Key::DPadDown))  sel = MenuLayout::Move(sel, 0, 1);
            // Stylet : le bouton touché se sélectionne, et s'ouvre quand on lève le stylet dessus.
            if (Touch::IsDown())
            {
                UIntVector p = Touch::GetPosition();
                touched = MenuLayout::ButtonAt((int)p.x, (int)p.y);
                if (touched >= 0)
                    sel = touched;
            }
            else if (touched >= 0)
            {
                chosen = touched;
                break;
            }

            LocalLink::Snapshot st = LocalLink::Get();
            std::string sig = std::to_string(sel) + "|" + st.nearName;
            for (int i = 0; i < LocalLink::Snapshot::kUiTexts; i++)
                sig += "|" + st.uiText[i] + (st.uiText[i].empty() || LocalLink::GetImage(st.uiText[i]) ? "" : "?");
            sig += st.cards[0].icon + (LocalLink::GetImage(st.cards[0].icon) ? "+" : "-");
            sig += Ui("pss_icon_base") ? "B" : "b";
            sig += Ui("window_lt") ? "W" : "w";
            if (sig != lastSig)
            {
                lastSig = sig;
                dirty = 2;
            }
            if (dirty > 0)
            {
                dirty--;
                Draw(OSD::GetBottomScreen(), st, sel);
                OSD::SwapBuffers();
            }
            Sleep(Milliseconds(16));
        }
        Hud::suspended = false;
        if (!wasPaused)
            Process::Play();
        return chosen == MenuLayout::kBack ? -1 : chosen;
    }
}
