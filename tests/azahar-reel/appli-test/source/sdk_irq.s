@ Copie de la forme du code du SDK officiel (GSPGPU RegisterInterruptRelayQueue), pour que
@ CTRPluginFramework trouve le motif qu'il cherche dans un vrai jeu. Appli de TEST uniquement.
    .arm
    .section .text.sdk_register_irq, "ax", %progbits
    .global sdk_register_irq
    .type sdk_register_irq, %function
    .align 2
sdk_register_irq:
    .word 0xE92D4070, 0xE1A06003, 0xE59D5010, 0xEE1D3F70, 0xE2834080, 0xE59F3034, 0xE3A0C000
    .word 0xE584100C, 0xE9841004, 0xE5843000, 0xE5900000, 0xEF000032, 0xE2101102, 0x4A000004
    .word 0xE5940008, 0xE5850000, 0xE5940010, 0xE5860000, 0xE5940004, 0xE8BD8070, 0x00130042
