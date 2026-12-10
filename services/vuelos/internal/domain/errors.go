package domain

import "errors"

// Errores del dominio. Las capas de afuera los traducen a los códigos del contrato
// (openapi.yaml): ErrInvalidFlight a INVALID_REQUEST, ErrInvalidTransition a
// INVALID_TRANSITION, ErrNotOwner a NOT_FLIGHT_OWNER, ErrNotFound a FLIGHT_NOT_FOUND y
// ErrFlightNumberTaken a FLIGHT_NUMBER_TAKEN y ErrSlotOutOfWindow a
// SLOT_OUT_OF_WINDOW.
var (
	ErrInvalidFlight     = errors.New("datos del vuelo inválidos")
	ErrInvalidTransition = errors.New("transición de estado no permitida")
	ErrNotOwner          = errors.New("el vuelo es de otra aerolínea")
	ErrNotFound          = errors.New("vuelo no encontrado")
	// ErrFlightNumberTaken: ya hay un vuelo no cancelado con ese número ese día (23.12).
	ErrFlightNumberTaken = errors.New("ya hay un vuelo con ese número ese día")
	// ErrSlotOutOfWindow: el bloque pedido está fuera de los horarios que se pueden pedir para
	// el vuelo (23.18, 23.19).
	ErrSlotOutOfWindow = errors.New("el slot está fuera del horario permitido")
)
