# ADR-008: Sistema de Diseño Apple Liquid Glass

- **Fecha:** 2026-12-07
- **Estado:** Aceptado
- **Decisores:** [@usuario-github]

## Contexto

La interfaz se usa tanto en escritorio (gestión, editor de etiquetas) como en móvil (escáner, consulta rápida en casa). Debe resultar moderna, coherente y accesible, con modos claro y oscuro sin parpadeo al cargar, y compatible con la personalización por temas.

## Opciones Consideradas

1. **Opción A:** Lenguaje visual Apple Liquid Glass (iOS 26 / macOS Tahoe) sobre Tailwind y shadcn-vue, con tokens CSS propios.
2. **Opción B:** Material Design 3.
3. **Opción C:** shadcn-vue con su estética por defecto.

## Decisión

Se elige la **Opción A**:

- **Material.** Superficies translúcidas con `backdrop-filter: blur(24px) saturate(180%)` sobre un fondo mesh-gradient, bordes especulares de 1px y sombras ambientales suaves.
- **Geometría.** Squircles de 24 a 32px y píldoras (`9999px`). Navegación en un dock flotante, abajo en móvil y arriba o a la izquierda en escritorio.
- **Movimiento.** Transiciones de resorte `cubic-bezier(0.22, 1, 0.36, 1)` en 280ms y escala 1.02 en hover, respetando `prefers-reduced-motion`.
- **Temas.** Light Glass (`bravohome`) y Dark Glass (`glassdark`) con conmutador de un clic, más 29 temas HSL. El script bloqueante `set-theme.js` evita el FOUC.

## Justificación

- Coherencia con las plataformas Apple que usa gran parte del público objetivo.
- Los tokens se aplican sobre las variables CSS de shadcn-vue, así que los componentes accesibles de Reka UI se conservan.
- El dock inferior en móvil mejora el uso con una mano junto al escáner.

## Consecuencias

### Positivas

- Identidad visual diferenciada y consistente.
- Temas intercambiables sin tocar componentes.

### Negativas / Inconvenientes

- `backdrop-filter` tiene coste de GPU en dispositivos modestos; se limita el número de capas superpuestas.
- El contraste sobre fondos translúcidos debe verificarse contra WCAG AA en cada tema.

## Referencias

- [Documento de diseño, sección 5.5](../design-doc.md)
