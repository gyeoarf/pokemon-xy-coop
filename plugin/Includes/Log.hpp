// Journal de diagnostic : écrit dans le journal d'Azahar via svcOutputDebugString.
// Pour le voir : dans Azahar, filtre de journal « *:Info Debug.Emulated:Debug »
// (Émulation > Configurer > Débogage), puis chercher « COOP » dans azahar_log.txt.
#pragma once
#include <3ds.h>
#include <cstdio>

#define COOP_LOG(...) do { char m_[128]; int n_ = snprintf(m_, sizeof(m_), "COOP " __VA_ARGS__); \
    if (n_ > (int)sizeof(m_) - 1) n_ = sizeof(m_) - 1; if (n_ > 0) svcOutputDebugString(m_, n_); } while (0)
