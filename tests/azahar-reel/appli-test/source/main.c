#include <3ds.h>
#include <stdio.h>
int main(void) {
    gfxInitDefault();
    consoleInit(GFX_TOP, NULL);
    printf("\x1b[10;2HAppli de test (remplace le jeu)\n");
    u32 f = 0;
    while (aptMainLoop()) {
        hidScanInput();
        printf("\x1b[12;2Himage %lu   ", (unsigned long)f++);
        gfxFlushBuffers();
        gfxSwapBuffers();
        gspWaitForVBlank();
    }
    gfxExit();
    return 0;
}
