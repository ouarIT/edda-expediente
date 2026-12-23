# ADR-0004: Modelo de un solo profesional titular por bóveda en el MVP

- **Estado:** Aceptado
- **Fecha:** 2026-12-23

## Contexto

El ámbito objetivo inicial de **Edda** son psicólogos clínicos y psicoterapeutas en consultorio privado particular (persona física). Aunque la NOM-024-SSA3-2012 referencia autenticación individual y roles para sistemas multiusuario, implementar cuentas y roles en una sola base SQLite compartida sin aislamiento criptográfico real entre profesionales generaría una falsa sensación de seguridad y complejidad innecesaria en el MVP.

## Decisión

1. **Un solo profesional titular por bóveda en el MVP:**
   - No se crean tablas `users`, `roles`, permisos ni credenciales por usuario en `0001_initial_schema.sql`.
   - El soporte multiusuario local queda diferido explícitamente hasta diseñar un aislamiento criptográfico adecuado.
2. **Tabla `professionals` (plural, PK ULID):**
   - Columnas: `id`, `full_name`, `professional_license`, `created_at`, `updated_at`.
   - Sin `password_hash`, `email` ni `role`.
3. **Autoría e integridad referencial:**
   - Las tablas `evolution_notes`, `note_addenda`, `informed_consents`, `audit_events` y `backup_runs` referencian `professional_id` con `ON DELETE RESTRICT` (el perfil titular nunca se elimina físicamente).
   - En `audit_events` y `backup_runs`, `professional_id` es *nullable* (o admite actor de sistema) para registrar eventos previos al alta del titular (p. ej. inicialización de bóveda o migraciones automáticas).
4. **Snapshot inmutable del firmante:**
   - `evolution_notes` y `note_addenda` almacenan además una copia inmutable del nombre completo y la cédula profesional vigentes al momento de cerrar/firmar la nota, preservando la veracidad histórica exigida por la NOM-004 aunque el profesional actualice su perfil después.

## Consecuencias

- Esquema SQLite más pequeño, auditable y sin abstracciones prematuras.
- Conserva trazabilidad completa de autoría (`professional_id` + snapshot del firmante) compatible con una futura evolución controlada.
