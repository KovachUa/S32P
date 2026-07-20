package storage

import (
	"context"
	"errors"
)

var (
	ErrDataCorrupted = errors.New("local chunk corrupted: bitrot detected by ZFS")
	ErrChunkNotFound = errors.New("chunk not found on local backend")
	ErrZFSHealthBad  = errors.New("local zpool health is degraded")
)

// LocalBackend абстрагує взаємодію з локальним ZFS-сховищем ноди.
// На цьому рівні ми повністю покладаємося на магію файлової системи ZFS,
// залишаючи наш Go-код чистим і сфокусованим лише на P2P-логіці.
type LocalBackend interface {
	// Write зберігає сирі байти шарда у ZFS.
	// ZFS автоматично стискає дані (LZ4 або ZSTD) та розраховує криптографічні 
	// контрольні суми "на льоту" (Прозоре стиснення).
	Write(ctx context.Context, cid string, data []byte) error

	// Read повертає дані локального шарда.
	// Завдяки "Захисту від Bitrot", якщо диск фізично пошкодив дані, 
	// ZFS відмовиться їх читати, і цей метод поверне ErrDataCorrupted.
	// Після цього наша система зможе автоматично "вилікувати" чанк, 
	// підтягнувши його з інших нод через TopologyManager.
	Read(ctx context.Context, cid string) ([]byte, error)

	// CheckHealth моніторить стан фізичних дисків (аналог `zpool status`).
	// Дозволяє системі проактивно дізнаватися про відмову локального накопичувача.
	CheckHealth(ctx context.Context) error
}
