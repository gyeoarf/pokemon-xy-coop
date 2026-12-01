# Référence : modèle de combat → modèle de carte (Pokémon qui suit)

Implémentation de référence en Python pur, validée dans le jeu (X 1.0, Azahar 2127.0.1) le 1er décembre :
Bulbizarre, Dracaufeu et Lucario convertis s'affichent sur la carte, suivent le joueur, passent un combat,
une sauvegarde rechargée et un changement de carte. Rien du jeu n'est ici : tout se fait chez le joueur, depuis son jeu.

## Chaîne (`convert.py`)
1. `a/0/0/7` (GARC, entrées LZ11) : par forme, 8 entrées consécutives à partir de l'entrée E du modèle :
   E+0 conteneur `PC` (sous-fichier 0 = BCH du modèle), E+2 conteneur `PT` (sous-fichier 0 = BCH des textures normales),
   E+5 conteneur `PB` (sous-fichier 0 = paquet d'animations de combat), E+6 conteneur `PK` (sous-fichier 0 = paquet Poké Récré).
   E se trouve en cherchant `pm<espèce sur 4 chiffres>_<forme sur 2>` dans le BCH des entrées `PC` de plus de 60 Ko.
   Conteneur : 2 lettres, u16 nombre n, (n+1) u32 offsets, sous-fichier i = [off[i], off[i+1]).
2. Textures (`bchcat.shrink_textures`) : BCH de textures seul. Dictionnaire des textures à contenu+0x24 (ptr table, nombre, arbre).
   Structure de texture : 3 × (ptr commandes, nombre de mots) pour les unités 0/1/2, puis format (u8) à +0x18.
   Dans chaque bloc de commandes (paires donnée, en-tête) : registre 0x82/0x92/0x9A = (largeur<<16)|hauteur,
   0x85/0x95/0x9D = adresse des pixels relative à la section brute. Les RGBA8 (format 0) sont réduites d'un facteur 2
   par moyenne de blocs 2×2 ; pixels rangés par tuiles 8×8 en ordre de Morton ; la section brute est reconstruite
   (chaque texture alignée sur 0x80) et les deux registres réécrits dans les 3 blocs.
3. Fusion (`bchcat.merge`) : BCH v7 = en-tête 0x38 octets (magie, version, puis u32 : adresses contenu, chaînes, commandes,
   brut, relocations ; longueurs des 5 ; UnInit données, UnInit commandes). Pour chaque section (contenu aligné 4, chaînes 1,
   commandes 4, brut 0x80), on ajoute la section du BCH de textures à la suite de celle du modèle. Chaque relocation du BCH
   de textures (u32 : bits 0-24 décalage, 25-28 type de cible, 29-31 section source ; décalage en mots sauf si la cible est
   « chaînes » (1), alors en octets) est recopiée avec son décalage augmenté de la taille de la section source du modèle, et la
   valeur pointée est augmentée de la taille de la section cible du modèle (cibles : 0 contenu, 1 chaînes, 2/3 commandes,
   ≥4 brut). Puis le dictionnaire des textures du modèle (contenu+0x24, vide : nombre 0) reçoit (ptr+décalage, nombre,
   arbre+décalage) du BCH de textures ; ses relocations existent déjà dans le modèle. Les champs UnInit du modèle sont gardés
   tels quels (indispensable : sinon le jeu écrit les commandes des shaders à l'adresse 0). Fichier final : sections posées à
   0x38, chaînes à la suite, commandes alignées 0x10, brut aligné 0x80, relocations à la suite.
4. Animations (`mk.py`) : paquet = u32 nombre n, n u32 offsets (0 = absent), 4 octets recopiés de la source, puis les entrées
   alignées sur 4. Entrée 0 = squelette (recopiée telle quelle). Paquet de carte : n = 173 ; 1 = arrêt, 3 = marche,
   4 = course, 80 = recopie de l'arrêt. fnSetAnim prend (emplacement + 1). Choix : arrêt = PB 1 ; marche et course = PK 26
   s'il existe, sinon PK 24, sinon PB 1.
   Animation : u16 nombre d'octals, u16 nombre d'images, octals par paquets de 8 dans 3 octets, listes d'images clés
   (u8, ou u16 si plus de 255 images, avec alignement sur 2 avant), alignement 4, puis les données. Octals à partir du 3e :
   pour chaque os, 3 vecteurs (translation, rotation, échelle) ; 1 = vecteur absent, sinon un octal par composante :
   0 zéro, 2/3/4 angles constants, 5 float constant, 6 liste linéaire (n+2 floats), 7 liste d'Hermite (2×(n+2) floats).
5. Échelle (`mk.motion_scale`) : le moteur ignore l'échelle des os du BCH ; elle s'écrit dans chaque animation sur l'os 0 :
   translation multipliée par k, vecteur d'échelle créé (5,5,5 + k,k,k) s'il est absent, multiplié sinon.
   Les modèles de combat sont en centimètres : k = 0,258, borné pour que k × haut reste entre 8 et 50 unités, où
   haut = 5e float de la métadonnée `$BBoxMinMax` du modèle (`convert.meta_floats`).
6. Conteneur de carte « MM » : `MM`, u16 2, 3 u32 offsets (0x80, …), en-tête complété à 0x80, sous-fichiers alignés 0x80 :
   [BCH fusionné, paquet d'animations]. Compressé en LZ11, il remplace ou ajoute une entrée de `a/0/2/1` ;
   l'entrée de 0x18 octets correspondante de `a/0/2/2` porte l'index de ressource en +0x14.

## Sommes de contrôle des essais (jeu X 1.0 ; tailles en octets, SHA-256)
Voir le message du fil : les fichiers eux-mêmes restent sur le Mac.

## Ajouter des modèles sans en remplacer (vérifié en jeu)
`mk.garc_append` reconstruit `a/0/2/1` avec des entrées en plus à la fin (index 286 et suivants). `a/0/2/2` n'est pas modifié :
le pilote écrit lui-même dans la table de zone une entrée de 0x18 octets copiée de celle du modèle 0x1012, avec un numéro
de modèle libre (0x1800 + rang) en +0 et l'index de la ressource ajoutée en +0x14, puis charge et crée comme d'habitude.
Changer de Pokémon suiveur ne demande alors plus de relancer le jeu.
