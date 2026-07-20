package object

import (
	"context"
	"io"
)

// ObjectUpdater абстрагує логіку "розумного" оновлення об'єктів на базі Merkle DAG.
// Вона гарантує "Ефективні оновлення", оскільки замінює лише модифіковані чанки,
// що дозволяє суттєво зекономити дисковий простір та пропускну здатність мережі.
type ObjectUpdater interface {
	// Patch перезаписує частину існуючого файлу (з коренем originalRootCID) 
	// новими даними (newData), починаючи зі зсуву (offset).
	// 
	// Усі незмінені гілки дерева не копіюються фізично (працює глобальна дедуплікація), 
	// а просто отримують нові вказівники.
	// Повертає новий кореневий вузол (RootNode) оновленого дерева.
	Patch(ctx context.Context, originalRootCID string, offset int64, newData io.Reader) (*DAGNode, error)

	// Merge миттєво об'єднує декілька існуючих Merkle-дерев у одне спільне дерево.
	// Це ключовий метод для реалізації надшвидкого S3 Multipart Upload.
	// Зшивання 1000 частин по 5 ГБ кожна займе лічені мілісекунди, 
	// оскільки створюються лише нові метадані (хеші), без фізичного копіювання байтів.
	Merge(ctx context.Context, bucketID string, objectKey string, rootCIDs []string) (*DAGNode, error)
}
