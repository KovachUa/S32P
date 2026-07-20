package bucket

import (
	"context"

	"s32p/internal/core/object"
)

// ObjectIndex абстрагує роботу з безлімітним списком об'єктів у бакеті.
// Щоб уникнути обмежень на кількість файлів, ця абстракція спирається на 
// децентралізовані індекси (наприклад, Prolly Tree або Merkle-Patricia Trie), 
// що працюють поверх швидких Key-Value рушіїв (BadgerDB/LevelDB).
type ObjectIndex interface {
	// PutObject додає або оновлює метадані об'єкта (його RootCID) за заданим S3-ключем.
	// Час виконання: O(log N)
	PutObject(ctx context.Context, bucketID, key string, obj *object.Object) error

	// GetObject виконує швидкий пошук об'єкта за його ключем, витягуючи метадані.
	// Час виконання: O(log N)
	GetObject(ctx context.Context, bucketID, key string) (*object.Object, error)

	// ListObjects забезпечує ітерацію по мільйонах об'єктів без деградації продуктивності.
	// Підтримує фільтрацію за S3-префіксом (наприклад, "images/") та пагінацію через cursor.
	// Повертає зріз об'єктів, новий курсор для наступної сторінки, та помилку.
	ListObjects(ctx context.Context, bucketID, prefix, cursor string, limit int) ([]*object.Object, string, error)

	// DeleteObject видаляє метадані об'єкта з індексу бакета.
	// Примітка: фізичні чанки (DAG) на локальному ZFS зазвичай видаляються 
	// асинхронним процесом Garbage Collector-а після цього.
	DeleteObject(ctx context.Context, bucketID, key string) error
}
