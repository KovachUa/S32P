package consistency

import (
	"errors"
)

var (
	ErrInvalidQuorumConfig = errors.New("invalid quorum configuration: W+R must be > N, and W > N/2")
	ErrWriteQuorumFailed   = errors.New("write quorum not reached: failed to get W acknowledgments")
	ErrReadQuorumFailed    = errors.New("read quorum not reached: failed to get R responses")
)

// QuorumConfig описує математичну модель Dynamo для нашого Coordinator-а.
// Це серце децентралізованої моделі узгодженості.
type QuorumConfig struct {
	N int // Replication Factor: загальна кількість вузлів для метаданих об'єкта.
	W int // Write Quorum: мінімальна кількість вузлів, що мають підтвердити запис.
	R int // Read Quorum: мінімальна кількість вузлів для опитування при читанні.
}

// DefaultQuorum повертає класичну збалансовану конфігурацію для кластерів.
// N=3, W=2, R=2 — це золотий стандарт індустрії (Cassandra/DynamoDB).
func DefaultQuorum() QuorumConfig {
	return QuorumConfig{
		N: 3,
		W: 2,
		R: 2,
	}
}

// Validate перевіряє критичні математичні правила системи.
func (c QuorumConfig) Validate() error {
	if c.N <= 0 || c.W <= 0 || c.R <= 0 {
		return ErrInvalidQuorumConfig
	}

	// Правило 1 (Гарантія читання): W + R > N
	// Гарантує, що вузли, на які відбувся запис (W), і вузли, з яких ми читаємо (R), 
	// математично перетнуться принаймні на одній ноді, яка матиме найсвіжіші дані.
	if c.W+c.R <= c.N {
		return ErrInvalidQuorumConfig
	}

	// Правило 2 (Захист від Split-Brain): W > N/2
	// У випадку мережевого розриву (Network Partition) запис буде дозволено
	// лише тій частині кластера, яка має більшість нод.
	if c.W <= c.N/2 {
		return ErrInvalidQuorumConfig
	}

	return nil
}
