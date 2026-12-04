package domain

import "errors"

// Errores del dominio. Las capas de afuera los traducen a los códigos del contrato
// (openapi.yaml): ErrInvalidFlight a INVALID_REQUEST, ErrInvalidTransition a
// INVALID_TRANSITION, ErrNotOwner a NOT_FLIGHT_OWNER, ErrNotFound a FLIGHT_NOT_FOUND y
// ErrFlightNumberTaken a FLIGHT_NUMBER_TAKEN y ErrSlotBeforeSchedule a
// SLOT_BEFORE_SCHEDULE.
var (
	ErrInvalidFlight     = errors.New("datos del vuelo inválidos")
	ErrInvalidTransition = errors.New("transición de estado no permitida")
	ErrNotOwner          = errors.New("el vuelo es de otra aerolínea")
	ErrNotFound          = errors.New("vuelo no encontrado")
	// ErrFlightNumberTaken: ya hay un vuelo no cancelado con ese número ese día (23.12).
	ErrFlightNumberTaken = errors.New("ya hay un vuelo con ese número ese día")
	// ErrSlotBeforeSchedule: el bloque pedido empieza antes del horario publicado (23.18).
	ErrSlotBeforeSchedule = errors.New("el slot no puede empezar antes del horario publicado")
)
