# Marco Legal y Normativo en México (`COMPLIANCE_MX.md`)

> **Aviso importante:** Este documento es una **referencia técnica e informativa** para traducir requisitos normativos mexicanos a decisiones de diseño de software. **No constituye asesoría jurídica ni clínica**, y el uso de **Edda** (`edda-expediente`) **no garantiza por sí solo** el cumplimiento legal del consultorio. Antes de operar con expedientes reales, el profesional debe validar sus avisos, consentimientos y procedimientos con un abogado especializado en derecho sanitario y protección de datos.

**Última revisión normativa:** Diciembre de 2026.  
**Ámbito objetivo inicial:** Psicólogos clínicos y psicoterapeutas en **consultorio privado ambulatorio** en México (personas físicas o consultorios particulares).

---

## 1. Mapa de normas y leyes aplicables

| Norma / Ley | Vigencia / Referencia | Aplica a consultorio privado de psicología | Rol en este proyecto |
|---|---|---|---|
| **NOM-004-SSA3-2012** (*Del expediente clínico*) | Vigente (DOF 15 oct. 2012) | **Sí (obligatoria)** | Define la estructura clínica, conservación (5 años), confidencialidad y prohibición de tachaduras/enmendaduras. |
| **NOM-024-SSA3-2012** (*SIRES / Expediente Clínico Electrónico*) | Vigente (DOF 30 nov. 2012) | **Referencia técnica** (obligatoria para SIRES e intercambio en salud) | Guía los controles de autenticación, roles, integridad, disponibilidad y bitácora de auditoría. **Este software NO está certificado ante la DGIS.** |
| **LFPDPPP (2025)** (*Protección de Datos Personales en Posesión de los Particulares*) | **Vigente desde 21 mar. 2025** (DOF 20 mar. 2025; abrogó la de 2010) | **Sí (obligatoria)** | Rige datos sensibles de salud, Aviso de Privacidad, consentimiento expreso, Derechos ARCO, seguridad y notificación de vulneraciones. |
| **Ley General de Salud — Reforma Salud Digital (2026)** | **Vigente desde ene. 2026** (DOF 15 ene. 2026; Cap. VI Bis, arts. 71 Bis–71 Octies) | **Parcial / con matices** (ver sección 2.4) | Reconoce salud digital y telesalud. El art. 71 Quinquies dirige mandatos de implementación a **instituciones públicas**, no impone por sí solo ECE obligatorio a todo consultorio privado. |
| **Código Penal Federal (Arts. 210–211)** y códigos estatales | Vigente | **Sí (obligatoria)** | Tipifica el delito de **revelación de secretos** (agravado para profesionistas: 1–5 años de prisión y suspensión profesional). |
| **Ley Reglamentaria del Art. 5° Constitucional (Art. 36)** | Vigente | **Sí (obligatoria)** | Establece el deber legal de guardar secreto profesional, salvo informes obligatorios por ley. |
| **NOM-046-SSA2-2005** (*Violencia familiar, sexual y contra las mujeres*) | Vigente | **Sí (obligatoria)** | Excepción legal al secreto profesional: obligación de aviso al Ministerio Público ante casos aplicables. |
| **Código Ético del Psicólogo (SMP)** | Vigente (referencia deontológica) | **Sí (ética profesional)** | Confidencialidad, consentimiento informado, resguardo de registros y límites de confidencialidad. |
| **NOM-151-SCFI-2016** (*Conservación de mensajes de datos*) | Vigente | **Opcional / complementaria** | Sello de tiempo vía PSC para probar integridad y fecha cierta de documentos digitales (no sustituye la firma ni crea el consentimiento). |
| **NOM-025-SSA2-2014** (*Atención hospitalaria médico-psiquiátrica*) | Vigente | **No aplica** (solo unidades hospitalarias psiquiátricas) | Documentada solo para delimitar que queda fuera de alcance. |
| **LGPDPPSO** (*Sujetos Obligados*) | Vigente (reformada 2025) | **No aplica a privados** (aplica a instituciones/universidades públicas) | Si el software se usa en una universidad o clínica pública, el responsable debe cumplir esta ley en lugar de la LFPDPPP. |

---

## 2. Detalle por marco normativo

### 2.1 NOM-004-SSA3-2012 (Del expediente clínico)
Aplica a todo profesional de la salud que brinde atención médica/clínica en sectores público, social y privado, incluyendo psicología clínica y psicoterapia.

Numerales clave traducidos al diseño del software:
- **Numeral 5.4 (Propiedad y conservación):** El expediente es propiedad del prestador de servicios que lo genera, pero el paciente es titular de su información. Debe conservarse por un **mínimo de 5 años contados a partir de la fecha del último acto médico/clínico** (cada nueva sesión reinicia el plazo).
- **Numeral 5.5 (Confidencialidad):** Los datos personales y clínicos son confidenciales y están protegidos por el secreto profesional. Solo se entregan mediante solicitud escrita del paciente, representante legal, autoridad judicial o motivos previstos por ley.
- **Numeral 5.6 (Resumen clínico):** Obligación de proporcionar información verbal y expedir **resúmenes clínicos** cuando se soliciten por escrito.
- **Numeral 5.10 (Integración cronológica):** Los registros deben integrarse de manera continua y cronológica.
- **Numeral 5.11 (Sin tachaduras ni enmendaduras):** Prohíbe alterar o borrar registros previos. En formato electrónico esto se traduce en **notas cerradas inmutables**: cualquier corrección debe ser una **adenda** nueva con fecha, hora y autor, preservando intacto el registro original.
- **Numeral 6.1 (Historia clínica):** Debe contener en orden: ficha de identificación, antecedentes heredo-familiares, personales patológicos y no patológicos (incluyendo consumo de tabaco, alcohol y sustancias), padecimiento actual/motivo de consulta, evaluación/exploración pertinente, resultados previos, diagnósticos o problemas clínicos (catálogo oficial como **CIE-10**), pronóstico e indicación/plan terapéutico.
- **Numeral 6.2 (Nota de evolución):** En cada sesión se registra fecha y hora, evolución y actualización del cuadro, avances o cambios en el plan terapéutico, nombre completo, cédula profesional y firma del responsable.
- **Numeral 10.1 (Cartas de consentimiento informado):** Documentos firmados donde se establece el encuadre terapéutico, alcances, confidencialidad y sus límites legales.

### 2.2 NOM-024-SSA3-2012 (SIRES / Expediente Clínico Electrónico)
Establece los objetivos funcionales y especificaciones de seguridad para sistemas electrónicos de registro en salud:
- **Autenticación individual y roles:** Prohibido compartir cuentas genéricas; control de acceso por menor privilegio.
- **Confidencialidad, integridad y disponibilidad:** Cifrado de datos en reposo y en respaldos, preservación histórica y recuperación ante fallas.
- **Bitácora de auditoría inmutable:** Registrar automáticamente quién accedió, qué consultó o registró, y fecha/hora exacta, sin posibilidad de borrado silencioso.
- **Identificación y catálogos:** Soporte para identificación unívoca (CURP como campo opcional/recomendado) y catálogo diagnóstico estándar (**CIE-10**).
- **Aclaración crítica sobre certificación:** La Dirección General de Información en Salud (**DGIS**) coordina la evaluación de conformidad y certificación NOM-024. **`Edda` (`edda-expediente`) NO está certificado por la DGIS** y no debe promocionarse como software certificado.

### 2.3 Nueva LFPDPPP (DOF 20 de marzo de 2025, vigente desde 21 de marzo de 2025)
Abrogó la ley de 2010 e introdujo un cambio institucional fundamental:
- **Nueva autoridad reguladora:** El **INAI dejó de existir**. Las facultades de supervisión, verificación y sanción en protección de datos en posesión de particulares pasaron a la **Secretaría Anticorrupción y Buen Gobierno (SABG)**. *Cualquier Aviso de Privacidad que siga citando al INAI está desactualizado.*
- **Datos personales sensibles (salud):** El estado de salud presente y futuro (incluyendo salud mental) es dato sensible. Exige **consentimiento expreso y por escrito** (firma autógrafa, firma electrónica o mecanismo fehaciente equivalente), separado de otros términos.
- **Aviso de Privacidad (Arts. 14–16):** Obligatorio antes de recabar cualquier dato del paciente, especificando identidad del responsable, finalidades, transferencias (si existieran) y medios para ejercer Derechos ARCO.
- **Derechos ARCO y decisiones automatizadas:** Acceso, Rectificación, Cancelación, Oposición y derecho explícito a oponerse a decisiones automatizadas sin intervención humana.
  - *Nota práctica:* La cancelación de datos en un expediente clínico está sujeta al **periodo de bloqueo/conservación legal de 5 años** de la NOM-004 (no se borra arbitrariamente antes de cumplir la obligación sanitaria).
- **Medidas de seguridad (Arts. 18–19):** Obligación de implementar medidas administrativas, técnicas y físicas contra daño, pérdida, alteración, destrucción o acceso no autorizado.
- **Vulneraciones de seguridad (Art. 19):** Si ocurre una filtración o pérdida que afecte de forma significativa derechos patrimoniales o morales del paciente, el responsable debe **notificar de inmediato al titular**.
- **Sanciones:** Multas de hasta **320,000 UMAs**, con agravante de **duplicarse** cuando involucran datos personales sensibles.
- **Responsable vs. Encargado (clave para software local-first):**
  - El psicólogo/consultorio es siempre el **Responsable** del tratamiento.
  - Mientras el autor del proyecto **solo publique código abierto** y no hospede, instale remotamente ni tenga acceso a los datos, no actúa como Encargado.
  - Si un tercero (o el autor) hospeda instancias, administra respaldos o accede a bases de datos de pacientes, cambia su papel y puede convertirse en **Encargado**, requiriendo contrato y obligaciones directas.

### 2.4 Reforma a la Ley General de Salud en materia de Salud Digital (DOF 15 de enero de 2026)
Incorporó el Capítulo VI Bis (artículos 71 Bis a 71 Octies):
- Reconoce formalmente la **salud digital**, la **telesalud** y la interoperabilidad del expediente clínico bajo la rectoría de la Secretaría de Salud (Art. 71 Quater).
- **Alcance exacto del Artículo 71 Quinquies:** Sus mandatos de implementación (evaluación de infraestructura, capacitación continua, coordinación interinstitucional y medición) se dirigen textualmente a las **instituciones públicas** prestadoras de servicios de salud.
- **Sector privado:** Si un consultorio privado adopta expediente electrónico o brinda telesalud, debe apegarse a los estándares técnicos de seguridad, privacidad, consentimiento informado digital y normatividad emitida por la Secretaría de Salud (NOM-004 / NOM-024).
- **Regla de comunicación del proyecto:** No afirmar que esta reforma obliga legalmente a todo psicólogo privado a abandonar el papel; esa afirmación es disputada y depende de reglamentación secundaria e interpretación jurídica.

### 2.5 Secreto profesional y límites legales
- **Ley Reglamentaria del Art. 5° Constitucional (Art. 36):** Obliga a todo profesionista a guardar estrictamente el secreto de los asuntos confiados por sus clientes, salvo informes obligatorios por ley.
- **Código Penal Federal (Arts. 210 y 211):** Sanciona la revelación de secretos sin justa causa; cuando la comete un profesionista o técnico, la pena se agrava a **1 a 5 años de prisión**, multa y **suspensión profesional de 2 meses a 1 año** (además de los códigos penales estatales aplicables).
- **Límites legales al secreto (justa causa):**
  - **NOM-046-SSA2-2005:** Obligación de aviso al Ministerio Público ante casos de violencia familiar, sexual o contra las mujeres conforme al procedimiento de la norma.
  - Riesgo grave e inminente para la vida o integridad del paciente o de terceros.
  - Mandato de autoridad judicial competente.
  - Protección de menores o personas incapaces ante delitos graves conforme a la legislación aplicable.

### 2.6 Firma electrónica y NOM-151-SCFI-2016
- Para el MVP, el camino de menor riesgo legal para **Consentimiento Informado** y **Aviso de Privacidad** es recabar **firma autógrafa en papel** y adjuntar/vincular el escaneo en el expediente (conservando el original físico), o bien registrar la referencia del documento firmado.
- Si en futuras versiones se implementa firma electrónica dentro de la app, deberá recordarse que la **NOM-151-SCFI-2016** (constancia de conservación con sello de tiempo vía Prestador de Servicios de Certificación) sirve para probar **integridad y fecha cierta** posterior a la firma, pero **no** sustituye por sí misma los requisitos de validez del consentimiento.

---

## 3. Matriz de trazabilidad: Requisito legal → Control técnico vs. Responsabilidad del psicólogo

| Requisito normativo | Qué cubre el software (`Edda` / `edda-expediente`) | Qué sigue siendo responsabilidad del psicólogo |
|---|---|---|
| **NOM-004 (5.4): Conservación 5 años** | Respaldos cifrados con `age`, prueba obligatoria de restauración en el primer arranque, alertas de respaldo atrasado y exportación portable (PDF + JSON). | Guardar su llave de recuperación impresa, mantener activo su medio de respaldo (Drive/disco externo) y conservar respaldos mínimo 5 años tras la última sesión. |
| **NOM-004 (5.11): Sin tachaduras/enmendaduras** | Notas cerradas inmutables (bloqueadas en app y triggers SQLite); correcciones solo mediante adendas fechadas. | Redactar notas clínicas objetivas, con lenguaje técnico y sin abreviaturas ambiguas; cerrar sus notas oportunamente. |
| **NOM-004 (6.1 y 6.2): Estructura clínica** | Plantillas con campos mínimos (ficha, historia clínica, nota de evolución, CIE-10, fecha/hora, nombre y cédula). | Capturar información veraz, completa y acorde a su criterio clínico y cédula profesional vigente. |
| **NOM-004 (5.6): Resumen clínico** | Exportación limpia a PDF fechado y estructurado. | Validar el contenido y entregarlo solo ante solicitud escrita legitimada. |
| **NOM-024: Confidencialidad y bitácora** | SQLite cifrado con AES-XTS-256 (`vfs/xts`), contraseña maestra con Argon2id, bloqueo por inactividad y bitácora `append-only`. | Usar contraseña fuerte, activar cifrado de disco del SO (BitLocker/LUKS), no compartir su sesión y proteger físicamente su laptop. |
| **LFPDPPP (2025): Aviso de privacidad y consentimiento** | Espacio para registrar fecha/estado de firma de Aviso de Privacidad y Consentimiento Informado + plantillas base informativas. | Redactar/validar con abogado su Aviso de Privacidad (citando a la **SABG**, no al INAI) y recabar consentimiento expreso y por escrito antes de tratar datos. |
| **LFPDPPP (2025): Derechos ARCO** | Búsqueda rápida y exportación completa de datos del titular (PDF + JSON) para atender solicitudes de Acceso/Rectificación. | Responder solicitudes ARCO en los plazos de ley y aplicar bloqueo/conservación sanitaria de 5 años antes de cualquier cancelación definitiva. |
| **LFPDPPP (Art. 19): Vulneraciones** | Paquete de diagnóstico sanitizado sin PHI; bitácora local para investigar accesos. | Notificar de inmediato a los pacientes afectados si ocurre robo de equipo, ransomware o fuga de datos. |
| **NOM-046 / Secreto profesional** | Cifrado local y ausencia de telemetría o servidores de terceros. | Cumplir protocolos éticos y legales de aviso al Ministerio Público o autoridad competente cuando aplique. |

---

## 4. Qué NO cubre este software (Declaración explícita)

1. **No cuenta con certificación oficial de la DGIS** bajo la NOM-024-SSA3-2012.
2. **No incluye constancias de conservación NOM-151** ni firma electrónica avanzada (e.firma) en el MVP.
3. **No protege contra un equipo comprometido:** si la laptop del psicólogo tiene malware, keylogger o contraseña débil compartida, el cifrado local no puede impedir el acceso mientras la bóveda esté abierta.
4. **No recupera datos si se pierden contraseña y llave de recuperación:** al ser cifrado local real sin servidor central, nadie (ni el autor) puede descifrar una bóveda sin sus llaves.
