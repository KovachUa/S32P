package object

// DAGNode представляє вузол у структурі Merkle DAG.
// Ця абстракція лежить в основі ефективних оновлень та глобальної дедуплікації.
type DAGNode struct {
	// CID (Content Identifier) — криптографічний хеш цього вузла (наприклад, алгоритм BLAKE3).
	CID string `json:"cid"`

	// Links — масив посилань (CID) на дочірні вузли.
	// Якщо масив порожній, це "leaf" (листок) дерева, і його CID напряму
	// вказує на фізичний чанк байтів, що лежить на локальному ZFS.
	Links []string `json:"links,omitempty"`

	// DataSize — кумулятивний розмір даних під цим вузлом.
	// Для leaf-вузла це розмір самого чанка (наприклад, 4MB).
	// Для кореневого вузла це розмір всього файлу.
	DataSize int64 `json:"data_size"`
}

// NewDAGNode створює новий вузол дерева Merkle DAG.
func NewDAGNode(cid string, links []string, dataSize int64) *DAGNode {
	return &DAGNode{
		CID:      cid,
		Links:    links,
		DataSize: dataSize,
	}
}

// IsLeaf перевіряє, чи є вузол кінцевим (не має нащадків).
// Якщо так, його CID напряму відповідає за фізичний блок даних (чанк).
func (n *DAGNode) IsLeaf() bool {
	return len(n.Links) == 0
}
