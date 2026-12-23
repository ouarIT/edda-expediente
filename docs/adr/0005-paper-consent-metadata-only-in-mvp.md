# ADR-0005: Registro documental de consentimientos en papel (solo metadatos, sin BLOBs en SQLite)

- **Estado:** Aceptado
- **Fecha:** 2026-12-23

## Contexto

En [COMPLIANCE_MX.md](../../COMPLIANCE_MX.md) se determinó que, para el MVP, el camino de menor riesgo jurídico para el Consentimiento Informado y el Aviso de Privacidad es recabar firma autógrafa en papel. Se debía decidir si almacenar escaneos (PDF/imagen) dentro de SQLite, en archivos cifrados aparte o limitar el MVP a metadatos de referencia.

## Decisión

1. **Solo metadatos de referencia en el MVP:**
   - La aplicación registra metadatos trazables del documento firmado en papel: tipo de documento (consentimiento informado / aviso de privacidad), fecha de firma, versión del documento, folio o ubicación del resguardo físico, estado y `professional_id`.
   - Si `informed_consents` agrupa ambos documentos, incluirá una columna `document_type` con restricción `CHECK` explícita (p. ej. `'informed_consent'`, `'privacy_notice'`); alternativamente podrá separarse solo si el dominio lo justifica antes de congelar `0001_initial_schema.sql`.
2. **Prohibición de BLOBs en SQLite:**
   - Se descarta almacenar escaneos o binarios como BLOBs dentro de `vault.db` para evitar inflar la base de datos, degradar el snapshot en memoria (ADR-0002) y complicar la recuperación.
   - El respaldo del MVP se mantiene como un único archivo `.sqlite.age`.
3. **Fase futura (`v1.1+`):**
   - El soporte de adjuntos escaneados se implementará como archivos `.age` independientes fuera de SQLite, con visor integrado en memoria y respaldo empaquetado.

## Alcance jurídico

- Este control aporta orden y trazabilidad documental dentro del expediente electrónico, pero **no sustituye por sí solo el cumplimiento legal**. El resguardo físico del documento original con firma autógrafa sigue siendo responsabilidad exclusiva del psicólogo.
