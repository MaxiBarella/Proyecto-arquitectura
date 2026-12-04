package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	driver "github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/MaxiBarella/Proyecto-arquitectura/services/vuelos/internal/domain"
)

// PageSize es la cantidad de vuelos por página (14.4).
const PageSize = 20

// Open abre la conexión a MySQL y verifica que responda. El DSN sale de la
// variable MYSQL_DSN y tiene que incluir parseTime=true&loc=UTC.
func Open(ctx context.Context, dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(gormmysql.Open(dsn), &gorm.Config{
		// Los errores de la base llegan como gorm.ErrDuplicatedKey y similares.
		TranslateError: true,
		Logger:         logger.Default.LogMode(logger.Silent),
		NowFunc:        func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("conectar con MySQL: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("MySQL no responde: %w", err)
	}
	return db, nil
}

// Repository guarda los vuelos y su outbox en MySQL.
type Repository struct {
	db  *gorm.DB
	now func() time.Time
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db, now: func() time.Time { return time.Now().UTC() }}
}

// conflictAttempts es cuántas veces se corre una transacción si MySQL la corta por un choque
// con otra simultánea (ADR-004, 28.2): lo mismo que Pistas.
const conflictAttempts = 3

// Errores de MySQL por un choque entre transacciones. En los dos, la transacción se deshace
// entera (gorm hace el rollback), así que correrla de nuevo no duplica nada.
const (
	errDeadlock        = 1213 // interbloqueo: MySQL corta una de las dos transacciones
	errLockWaitTimeout = 1205 // se venció la espera de un bloqueo
)

// transaction corre fn en una transacción y la vuelve a correr entera, hasta
// conflictAttempts veces, si choca con otra simultánea.
func (r *Repository) transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return retryOnConflict(ctx, func() error {
		return r.db.WithContext(ctx).Transaction(fn)
	})
}

// retryOnConflict corre run hasta conflictAttempts veces mientras falle por un choque entre
// transacciones. Cualquier otro error, o el pedido cancelado, corta los intentos.
func retryOnConflict(ctx context.Context, run func() error) error {
	var err error
	for attempt := 1; attempt <= conflictAttempts; attempt++ {
		err = run()
		if !isConflict(err) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

func isConflict(err error) bool {
	var e *driver.MySQLError
	return errors.As(err, &e) && (e.Number == errDeadlock || e.Number == errLockWaitTimeout)
}

// Create guarda un vuelo nuevo y sus eventos en una sola transacción.
func (r *Repository) Create(ctx context.Context, f *domain.Flight, events ...domain.Event) error {
	return r.transaction(ctx, func(tx *gorm.DB) error {
		if err := tx.Create(toRow(f)).Error; err != nil {
			// El único índice que puede chocar al crear es el del número del día (23.12).
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return domain.ErrFlightNumberTaken
			}
			return fmt.Errorf("guardar el vuelo: %w", err)
		}
		return insertEvents(tx, f.Version, events)
	})
}

// Get devuelve un vuelo, o domain.ErrNotFound.
func (r *Repository) Get(ctx context.Context, id string) (*domain.Flight, error) {
	var row flightRow
	err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("leer el vuelo: %w", err)
	}
	return row.toDomain(), nil
}

// ListByAirline devuelve una página de los vuelos de una aerolínea (RN-30),
// ordenados por el horario que vale (RN-39), y cuántos hay en total. Si status
// no está vacío, filtra por ese estado.
func (r *Repository) ListByAirline(ctx context.Context, airline string, status domain.Status, page int) ([]domain.Flight, int64, error) {
	if page < 1 {
		page = 1
	}
	q := r.db.WithContext(ctx).Model(&flightRow{}).Where("airline = ?", airline)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("contar los vuelos: %w", err)
	}
	var rows []flightRow
	err := q.Order("COALESCE(block_start, scheduled_at), id").
		Limit(PageSize).Offset((page - 1) * PageSize).
		Find(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("listar los vuelos: %w", err)
	}
	flights := make([]domain.Flight, len(rows))
	for i := range rows {
		flights[i] = *rows[i].toDomain()
	}
	return flights, total, nil
}

// Change es un cambio sobre un vuelo (domain.Change).
type Change = domain.Change

// Update aplica un cambio a un vuelo dentro de una transacción. Lee el vuelo con
// SELECT ... FOR UPDATE: si otro pedido lo está cambiando, espera a que termine y
// trabaja sobre el estado nuevo. Guarda el vuelo con la versión siguiente y los
// eventos en la misma transacción. Si la transacción choca con otra, change se vuelve
// a llamar sobre el vuelo leído de nuevo.
func (r *Repository) Update(ctx context.Context, id string, change Change) (*domain.Flight, error) {
	var updated *domain.Flight
	err := r.transaction(ctx, func(tx *gorm.DB) error {
		f, err := r.applyLocked(tx, id, change)
		updated = f
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ApplyMessage es Update para un consumidor de eventos (4.9). Registra el
// identificador del mensaje en la misma transacción: si ya estaba, no aplica nada
// y devuelve applied en false.
func (r *Repository) ApplyMessage(ctx context.Context, messageID, flightID string, change Change) (applied bool, err error) {
	err = r.transaction(ctx, func(tx *gorm.DB) error {
		processed := processedRow{MessageID: messageID, ProcessedAt: r.now()}
		if err := tx.Create(&processed).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return errAlreadyProcessed
			}
			return fmt.Errorf("registrar el mensaje: %w", err)
		}
		_, err := r.applyLocked(tx, flightID, change)
		return err
	})
	if errors.Is(err, errAlreadyProcessed) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

var errAlreadyProcessed = errors.New("mensaje ya procesado")

func (r *Repository) applyLocked(tx *gorm.DB, id string, change Change) (*domain.Flight, error) {
	var row flightRow
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("leer el vuelo: %w", err)
	}
	f := row.toDomain()
	events, err := change(f)
	if err != nil {
		return nil, err
	}
	f.Version = row.Version + 1
	if err := tx.Save(toRow(f)).Error; err != nil {
		return nil, fmt.Errorf("guardar el vuelo: %w", err)
	}
	if err := insertEvents(tx, f.Version, events); err != nil {
		return nil, err
	}
	return f, nil
}

func insertEvents(tx *gorm.DB, version int64, events []domain.Event) error {
	for _, e := range events {
		data, err := json.Marshal(e.Data)
		if err != nil {
			return fmt.Errorf("armar los datos del evento %s: %w", e.Type, err)
		}
		row := outboxRow{
			ID:            e.ID,
			Type:          e.Type,
			OccurredAt:    e.OccurredAt.UTC(),
			CorrelationID: e.CorrelationID,
			TraceParent:   nullable(e.TraceParent),
			DataVersion:   version,
			// Como texto: MySQL rechaza un JSON que llega como bytes.
			Data: string(data),
		}
		if err := tx.Create(&row).Error; err != nil {
			return fmt.Errorf("guardar el evento %s en el outbox: %w", e.Type, err)
		}
	}
	return nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// DueForCompletion devuelve hasta limit vuelos programados cuyo bloque terminó antes
// de now: los que hay que dar por finalizados (RN-32, F-22).
func (r *Repository) DueForCompletion(ctx context.Context, now time.Time, limit int) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).Model(&flightRow{}).
		Where("status = ? AND block_start <= ?", string(domain.Scheduled), now.UTC().Add(-domain.BlockDuration)).
		Order("block_start, id").Limit(limit).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("buscar los vuelos para finalizar: %w", err)
	}
	return ids, nil
}

// ListAfter devuelve hasta limit vuelos con id mayor que afterID, ordenados por id. Con
// el último id de cada tanda se pide la siguiente: así se recorren todos sin OFFSET,
// para reconstruir el índice (14.3).
func (r *Repository) ListAfter(ctx context.Context, afterID string, limit int) ([]domain.Flight, error) {
	var rows []flightRow
	err := r.db.WithContext(ctx).Where("id > ?", afterID).Order("id").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("listar los vuelos: %w", err)
	}
	flights := make([]domain.Flight, len(rows))
	for i := range rows {
		flights[i] = *rows[i].toDomain()
	}
	return flights, nil
}

// relayBatch es cuántos eventos toma el relay por vuelta.
const relayBatch = 100

// PublishPending publica los eventos del outbox en orden y borra los que salieron
// (4.4). Los toma con SELECT ... FOR UPDATE SKIP LOCKED: si la otra instancia de
// Vuelos está publicando unos, esta los saltea, así ninguno sale dos veces (4.21).
// Si uno falla, se detiene ahí y lo deja para la próxima vuelta, con los que siguen;
// los que ya salieron se borran igual.
//
// No se reintenta ante un choque con otra transacción: el relay vuelve a correr al
// segundo siguiente, y los eventos que no se borraron salen de nuevo (los consumidores
// son idempotentes, 4.9).
func (r *Repository) PublishPending(ctx context.Context, publish func(context.Context, domain.Event) error) (published int, err error) {
	var publishErr error
	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []outboxRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order("occurred_at, id").Limit(relayBatch).Find(&rows).Error
		if err != nil {
			return fmt.Errorf("leer el outbox: %w", err)
		}
		var done []string
		for _, row := range rows {
			if publishErr = publish(ctx, row.toEvent()); publishErr != nil {
				break
			}
			done = append(done, row.ID)
		}
		if len(done) > 0 {
			if err := tx.Delete(&outboxRow{}, "id IN ?", done).Error; err != nil {
				return fmt.Errorf("borrar los eventos publicados: %w", err)
			}
		}
		published = len(done)
		// Se devuelve nil para que la transacción confirme el borrado de lo publicado.
		return nil
	})
	if err != nil {
		return 0, err
	}
	return published, publishErr
}
