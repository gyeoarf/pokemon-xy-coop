@ Porte d'appel de coop (X/Y 1.0), posée en 0x53BEE0 à la place de « bl 0x108A88 » en 0x10682C.
@ Assemblée avec : llvm-mc -triple=armv6k-none-eabi -filetype=obj porte-appel.s, puis llvm-objcopy -O binary.
@ Boîte en 0x53BF80 : +0 drapeau (1 appeler, 3 appeler si le jeu est libre, 2 en cours, 4 refusé, 0 fait),
@ +4 fonction, +8..+0x14 r0-r3, +0x18 résultat, +0x1C compteur des tours de boucle, +0x20 cible d'origine.
@ Porte tenue par le plugin (COOP_PORTE_PLUGIN=1, plugin/Sources/LoopProbe.cpp) : même boîte, site laissé
@ d'origine ; le plugin écrit +0x24 « PLUG » (0x47554C50), +0x28 adresse de sa place de création,
@ +0x2C raison du dernier refus (1 processus, 2 main retirée, 3 carte chargée depuis moins de 120 tours).
@ Rien n'est écrit au-delà de +0x2F (0x53BFB0 et plus ne sont pas libres).
.arm
.org 0
cave:
  push {r0-r4, ip, lr}
  ldr ip, lit_mbox
  ldr r0, [ip]
  cmp r0, #1
  beq call
  cmp r0, #3
  bne count
  ldr r1, lit_proc
  ldr r2, [r1]
  ldrb r3, [r1, #0xc]
  orrs r2, r2, r3
  movne r0, #4
  strne r0, [ip]
  bne count
call:
  mov r0, #2
  str r0, [ip]
  ldr r4, [ip, #4]
  ldr r0, [ip, #8]
  ldr r1, [ip, #0xc]
  ldr r2, [ip, #0x10]
  ldr r3, [ip, #0x14]
  blx r4
  ldr ip, lit_mbox
  str r0, [ip, #0x18]
  mov r0, #0
  str r0, [ip]
count:
  ldr r0, [ip, #0x1c]
  add r0, r0, #1
  str r0, [ip, #0x1c]
  pop {r0-r4, ip, lr}
  ldr ip, lit_mbox
  ldr pc, [ip, #0x20]
lit_mbox: .word 0x0053BF80
lit_proc: .word 0x08C6701C
