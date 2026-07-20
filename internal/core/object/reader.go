package object

import (
	"context"
	"io"
)

// BlockStore абстрагує доступ до фізичних чанків (на локальному ZFS або через P2P мережу).
// Ця абстракція критично важлива для лінивого завантаження вузлів Merkle-дерева.
type BlockStore interface {
	// GetBlock повертає сирі байти для заданого кінцевого (leaf) CID.
	GetBlock(ctx context.Context, cid string) ([]byte, error)

	// GetNode повертає структурний проміжний вузол (DAGNode) для заданого CID,
	// щоб DAGReader міг зрозуміти, куди рухатися далі по дереву.
	GetNode(ctx context.Context, cid string) (*DAGNode, error)
}

// DAGReader абстрагує деревоподібну структуру об'єкта під стандартні інтерфейси Go.
// Це дозволяє віддавати 50-терабайтні файли клієнту через стандартний HTTP сервер 
// без будь-яких навантажень на оперативну пам'ять ноди (O(log N) споживання).
type DAGReader interface {
	io.Reader // Дозволяє потоково читати байти (NextChunk)
	io.Seeker // Дозволяє миттєво "стрибати" по файлу (HTTP Range запити)
	io.Closer // Звільняє ресурси після завершення читання
}

// Примітка щодо реалізації:
// Функція створення рідера виглядає так і ініціалізує процес "спуску" по дереву:
// func NewDAGReader(ctx context.Context, rootCID string, store BlockStore) (DAGReader, error)
