---
name: computer-use
description: Controla aplicativos e janelas do computador com desktop_snapshot e desktop_action.
---

Use `desktop_snapshot` e `desktop_action` para operar aplicativos e janelas do computador.

Regras:
- Se as ferramentas `desktop_*` não existirem, diga que o controle do computador não está disponível nesta sessão e que ele pode ser ligado em `/config` → **Controle do computador** (ou `localControl.desktop.enabled=true`). Se o usuário disser que já está ligado, explique que o modo de permissão atual pode não permitir essas ferramentas (os modos automático e plano não as anunciam).
- Se o erro disser `Local control is disabled`, oriente o usuário a ligar em `/config` → **Controle do computador**.
- Se a aprovação for negada (`Permission denied`) ou cancelada (`Permission approval cancelled`), diga que a ação não foi aprovada, sem dizer que o controle está desligado.
- Siga o ciclo **ler → agir → ler de novo**: capture o estado com `desktop_snapshot`, execute uma ação com `desktop_action` e leia novamente com `desktop_snapshot` para confirmar o resultado.
- Use sempre **refs qualificadas** (`@<snapshot_id>:eN`, nunca `@eN` sem prefixo). Em `STALE_REF` ou `AMBIGUOUS_TARGET`, faça novo `desktop_snapshot` (ou informe `window_id`).
- Só faça **retry** quando `error.disposition.retry == "safe"`.
- Só use `headed=true` com **permissão explícita** do usuário (nunca como fallback após falha headless).
- Só tire **screenshot** quando a árvore de acessibilidade não bastar.
- Para o guia completo de comandos e parâmetros, execute `desktop_action` com `command="skills"` e `args=["get","desktop"]`.
