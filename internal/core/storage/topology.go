package storage

import "errors"

var (
	ErrInvalidTopologyConfig = errors.New("invalid topology configuration")
	ErrDecodeFailed          = errors.New("failed to decode chunk: not enough healthy shards")
)

// TopologyPolicy визначає алгоритм резервування даних у P2P-кластері.
type TopologyPolicy string

const (
	// TopologyMirroring використовує просте дублювання (n-way).
	// Дані копіюються "як є". Забезпечує високу швидкість читання (доступ до найближчої копії).
	TopologyMirroring TopologyPolicy = "Mirroring"

	// TopologyErasureCoding використовує математику Reed-Solomon (n+m).
	// Забезпечує величезну економію дискового простору при збереженні високої надійності
	// (ідеально підходить для холодного зберігання та бекапів).
	TopologyErasureCoding TopologyPolicy = "ErasureCoding"
)

// TopologyConfig містить параметри для вибраного алгоритму надійності бакета.
type TopologyConfig struct {
	Policy TopologyPolicy
	N      int // Кількість копій (Mirroring) або кількість дата-шардів (Erasure Coding)
	M      int // Кількість шардів парності (використовується виключно для Erasure Coding)
}

// TopologyManager відповідає за підготовку чанків до фізичного розміщення в мережі.
// Завдяки цьому абстрагуванню, Kubernetes CSI або S3 Gateway нічого не знають 
// про фізичне розміщення дисків чи нод — кластер усе балансує сам.
type TopologyManager interface {
	// Encode приймає сирий масив байтів (чанк) і перетворює його на масив шардів.
	// Для Mirroring — це масив ідентичних копій.
	// Для Erasure Coding — це складні математичні зрізи (дата + парність).
	Encode(chunk []byte, config TopologyConfig) ([][]byte, error)

	// Decode збирає розрізнені шарди з мережі назад у цілісний чанк.
	// Метод автоматично "лікує" дані "на льоту", відновлюючи втрачені шарди, 
	// якщо кількість впавших нод не перевищує ліміт (M для EC, або N-1 для Mirroring).
	Decode(shards [][]byte, config TopologyConfig) ([]byte, error)
}
