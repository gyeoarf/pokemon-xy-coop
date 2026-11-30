// ImageStore : images envoyées par le compagnon (lues dans la ROM du joueur, sur SA machine).
// C++ pur (testé sur l'ordinateur), sans verrou : LocalLink le protège.
//   IMG <clé> <largeur> <hauteur>   début d'une image RGBA8 (4 octets par pixel, lignes de haut en bas)
//   IMGD <clé> <base64>             morceau de pixels
//   IMGE <clé>                      fin : l'image devient visible si la taille est complète
//   IMGX                            oublie toutes les images
#pragma once
#include <cstdint>
#include <map>
#include <memory>
#include <string>
#include <vector>

struct Image
{
    int                  w = 0, h = 0;
    std::vector<uint8_t> rgba;
    // Pixel (x, y) : pointeur sur r, g, b, a.
    const uint8_t *At(int x, int y) const { return &rgba[(size_t)(y * w + x) * 4]; }
};

class ImageStore
{
public:
    static constexpr int    kMaxSide = 512;
    static constexpr size_t kBudget = 2u << 20; // 2 Mo pour toutes les images

    // Traite une ligne IMG/IMGD/IMGE/IMGX. Renvoie false si ce n'en est pas une.
    bool ApplyLine(const char *line);
    std::shared_ptr<const Image> Get(const std::string &key) const;
    size_t Bytes(void) const { return _bytes; }
    size_t Count(void) const { return _done.size(); }

private:
    struct Pending { int w, h; std::vector<uint8_t> data; };
    std::map<std::string, Pending>                       _pending;
    std::map<std::string, std::shared_ptr<const Image>>  _done;
    size_t                                               _bytes = 0;
};

// Décodage base64 (alphabet standard, « = » final facultatif). Ajoute à out ; false si caractère invalide.
bool Base64Append(const char *s, std::vector<uint8_t> &out);
