package bucket

// ACLPolicy визначає політику доступу для бакета.
type ACLPolicy string

const (
	// ACLPrivate означає Zero-Trust шифрування. 
	// Усі чанки об'єктів шифруються унікальним ключем.
	// Читання та запис доступні ЛИШЕ власнику із SecretKey.
	ACLPrivate ACLPolicy = "Private"

	// ACLPublicRead означає, що бакет використовується для Static Web Hosting або CDN.
	// Читання дозволено всім (анонімно).
	// Запис доступний ЛИШЕ власнику із SecretKey.
	ACLPublicRead ACLPolicy = "PublicRead"

	// ACLWriteOnly означає "Скриньку для скарг" (Drop-Box).
	// Запис (створення файлів) дозволено всім.
	// Читання доступне ЛИШЕ власнику із SecretKey (всі файли шифруються при завантаженні).
	ACLWriteOnly ACLPolicy = "WriteOnly"
)
