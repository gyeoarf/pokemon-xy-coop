# Image de compilation reproductible du plugin 3GX.
# Base : devkitARM officiel, figé par empreinte (digest) pour que le build soit identique partout.
# CTRPluginFramework et 3gxtool sont compilés depuis les sous-modules git du dépôt (versions figées).
FROM devkitpro/devkitarm@sha256:116afba8df8453961de2936ffab20dd441edf4d682856c1ec8b0e53d7ed0bbf5

ENV DEVKITPRO=/opt/devkitpro \
    DEVKITARM=/opt/devkitpro/devkitARM \
    PATH=/opt/devkitpro/tools/bin:/opt/devkitpro/devkitARM/bin:$PATH

# 3gxtool (convertit l'ELF en .3gx)
COPY third_party/3gxtool /src/3gxtool
RUN cd /src/3gxtool && rm -rf build && mkdir build && cd build \
 && cmake .. -DCMAKE_BUILD_TYPE=Release -DGIT_SUBMODULE=OFF > /dev/null \
 && make -j"$(nproc)" \
 && install -m 755 3gxtool /opt/devkitpro/tools/bin/3gxtool

# CTRPluginFramework (libctrpf.a installée dans $DEVKITPRO/libctrpf)
# « -o libcwav-update » : les sous-modules sont déjà présents, pas de git dans l'image.
COPY third_party/ctrpf/Library /src/ctrpf/Library
RUN cd /src/ctrpf/Library && make -o libcwav-update install \
 && cp -r /src/ctrpf/Library/include/. $DEVKITPRO/libctrpf/include/

WORKDIR /work
