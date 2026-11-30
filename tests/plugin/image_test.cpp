// Tests sur l'ordinateur de ImageStore (lignes IMG/IMGD/IMGE/IMGX).
#include "ImageStore.hpp"
#include <cstdio>
#include <string>

static int fails = 0;
#define CHECK(c) do { if (!(c)) { printf("ÉCHEC %s:%d %s\n", __FILE__, __LINE__, #c); fails++; } } while (0)

int main()
{
    std::vector<uint8_t> v;
    CHECK(Base64Append("AAECAw==", v) && v.size() == 4 && v[3] == 3);
    v.clear();
    CHECK(Base64Append("/+8", v) && v.size() == 2 && v[0] == 0xFF && v[1] == 0xEF);
    CHECK(!Base64Append("ab$c", v));

    ImageStore s;
    CHECK(!s.ApplyLine("NEAR 1"));
    // 2x1 : pixels (1,2,3,4) et (5,6,7,8), envoyés en deux morceaux.
    CHECK(s.ApplyLine("IMG icon:25 2 1"));
    CHECK(s.ApplyLine("IMGD icon:25 AQIDBA=="));
    CHECK(s.Get("icon:25") == nullptr); // pas encore fini
    CHECK(s.ApplyLine("IMGD icon:25 BQYHCA=="));
    CHECK(s.ApplyLine("IMGE icon:25"));
    auto img = s.Get("icon:25");
    CHECK(img && img->w == 2 && img->h == 1 && img->At(1, 0)[0] == 5 && img->At(1, 0)[3] == 8);
    CHECK(s.Bytes() == 8 && s.Count() == 1);

    // Image incomplète : ignorée, l'ancienne reste.
    s.ApplyLine("IMG icon:25 2 1");
    s.ApplyLine("IMGD icon:25 AQIDBA==");
    s.ApplyLine("IMGE icon:25");
    CHECK(s.Get("icon:25") == img);

    // Trop de données ou base64 abîmé : abandon.
    s.ApplyLine("IMG a 1 1");
    s.ApplyLine("IMGD a AQIDBAUG");
    s.ApplyLine("IMGE a");
    CHECK(s.Get("a") == nullptr);
    s.ApplyLine("IMG b 1 1");
    s.ApplyLine("IMGD b AQ$D");
    s.ApplyLine("IMGE b");
    CHECK(s.Get("b") == nullptr);

    // Tailles refusées.
    s.ApplyLine("IMG c 0 4");
    s.ApplyLine("IMG d 9999 4");
    CHECK(s.Get("c") == nullptr && s.Get("d") == nullptr);

    // Remplacement : le budget compte la nouvelle taille seulement.
    s.ApplyLine("IMG icon:25 1 1");
    s.ApplyLine("IMGD icon:25 CQoLDA==");
    s.ApplyLine("IMGE icon:25");
    CHECK(s.Bytes() == 4 && s.Get("icon:25")->At(0, 0)[0] == 9);
    CHECK(img->w == 2); // l'ancienne image reste valide pour qui la tient encore

    CHECK(s.ApplyLine("IMGX"));
    CHECK(s.Count() == 0 && s.Bytes() == 0);

    if (fails) { printf("%d échec(s)\n", fails); return 1; }
    printf("image_test : tout est bon\n");
    return 0;
}
