## ADDED Requirements

### Requirement: Siguiente episodio tras finalizar sin autoplay obligatorio
Al completar un episodio, el reproductor SHALL conservar la oferta existente y, si existe un sucesor regular validado, persistirlo para Seguir viendo. La preferencia de autoplay SHALL seguir desactivada por defecto y su cuenta atrás y pausa de seguridad SHALL mantener las reglas actuales de cierre de medios y lease.

#### Scenario: Final natural con autoplay desactivado
- **WHEN** termina un episodio y el usuario no acepta la oferta inmediata
- **THEN** el episodio queda visto y el siguiente queda disponible en Seguir viendo
- **AND** no se abre otro episodio automáticamente

#### Scenario: Final natural con autoplay activado
- **WHEN** el autoplay está activo y se alcanza el disparador configurado existente
- **THEN** se conserva la validación del candidato, el cierre de la reproducción anterior y la pausa de seguridad antes de abrir el siguiente
