# ADR-0006: Firma de releases con Minisign y alojamiento en GitHub personal

- **Estado:** Aceptado
- **Fecha:** 2026-12-23

## Contexto

[CONVENTIONS.md](../../CONVENTIONS.md) establece que todo release debe publicar `SHA256SUMS.txt` y firma criptográfica de los artefactos, mientras que [AGENTS.md](../../AGENTS.md) exige estricto aislamiento laboral y propiedad intelectual personal. Un certificado Authenticode EV/OV para suprimir el aviso de Microsoft Defender SmartScreen implica costos y trámites recurrentes fuera del alcance inicial de un proyecto comunitario abierto.

## Decisión

1. **Firma criptográfica de integridad con Minisign:**
   - Cada release publicará `SHA256SUMS.txt` junto con su firma `SHA256SUMS.txt.minisig` generada con **Minisign**.
   - La llave privada de Minisign se resguardará estrictamente *offline* fuera del repositorio y de CI.
   - La llave pública se publicará en el repositorio y en el `README.md`.
   - No se utilizará certificado Authenticode en la etapa inicial; la guía de instalación documentará con transparencia cómo verificar la firma Minisign en Windows y por qué puede mostrarse el aviso de SmartScreen.
2. **Alojamiento y CI/CD en GitHub personal:**
   - El repositorio oficial se alojará en **GitHub** bajo la cuenta personal del autor, cumpliendo estrictamente el aislamiento laboral definido en [AGENTS.md](../../AGENTS.md) (sin correos, dominios, equipos ni credenciales laborales).
   - Los workflows de GitHub Actions fijarán las acciones externas por **SHA completo de commit** (*pinned by SHA*) y operarán con permisos mínimos (`permissions` explícito por job).

## Consecuencias

- Verificación criptográfica simple, auditable y gratuita para usuarios técnicos y auditores.
- Se mantiene transparencia total sobre el comportamiento de Windows SmartScreen sin prometer una experiencia de instalación sin advertencias hasta que exista firma Authenticode (si alguna vez se adopta).
