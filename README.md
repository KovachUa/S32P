# S32P: S3-Compatible P2P Storage System

S32P is a highly available, decentralized object storage system designed for modern Kubernetes-native and bare-metal environments. It combines the globally compatible Amazon S3 API with the resilience of a Peer-to-Peer (P2P) network and the reliability of ZFS.

[🇺🇦 Читати українською](#ukrainian-укр)

## Key Features

* **S3 Compatibility (AWS Signature V4):** Fully compatible with standard S3 clients (Boto3, AWS CLI, SDKs). Supports `Multipart Upload` and standard bucket ACLs.
* **P2P Architecture (libp2p):** No single point of failure. Uses mDNS/DHT for auto-discovery and Gossip-based CRDTs for metadata sync across nodes with zero latency.
* **Merkle DAG Objects:** Files are not stored as monolithic blocks. They are sliced into Content-Defined Chunks (FastCDC), hashed via BLAKE3, and organized as a Merkle Directed Acyclic Graph (DAG), eliminating traditional file size limits.
* **Global Deduplication:** Identical chunks are stored only once, drastically reducing storage costs.
* **Zero-Trust Encryption:** For private buckets, chunks are encrypted locally using AES-GCM and a key derived from your AWS Secret Key via Argon2 *before* leaving the node, maintaining deduplication via Convergent Encryption.
* **Kubernetes CSI Integration:** Acts as a persistent volume provider. Deploy to K8s and mount unlimited P2P S3 storage directly into Pods via FUSE.
* **ZFS Backend:** Leverages ZFS for local chunk storage, providing block-level compression (LZ4/ZSTD) and Bitrot protection out of the box.

## Quick Start

### Docker (recommended)
```bash
docker build -t s32p .
docker run -d --name s32p-node \
  -e S32P_BOOTSTRAP_TOKEN=my-cluster-secret \
  -e S32P_ZFS_POOL=tank/s32p \
  -p 9000:9000 -p 4001:4001 \
  --privileged \
  s32p
```

### From source
```bash
go build -o s32p ./cmd/s32p
S32P_BOOTSTRAP_TOKEN=my-cluster-secret ./s32p
```

### Interact using AWS CLI
```bash
aws --endpoint-url http://localhost:9000 s3 mb s3://mybucket
aws --endpoint-url http://localhost:9000 s3 cp myfile.txt s3://mybucket/
aws --endpoint-url http://localhost:9000 s3 ls s3://mybucket/
```

### Environment Variables
| Variable | Default | Description |
|---|---|---|
| `S32P_BOOTSTRAP_TOKEN` | `default-cluster-token` | Cluster authentication token |
| `S32P_PORT` | `4001` | libp2p listening port |
| `S32P_LISTEN_ADDR` | `0.0.0.0` | Bind address |
| `S32P_ZFS_POOL` | `tank/s32p` | ZFS pool/dataset path |
| `S32P_S3_PORT` | `9000` | S3 API Gateway port |

---

<a name="ukrainian-укр"></a>
# S32P: S3-сумісна P2P система зберігання

S32P — це децентралізована система об'єктного зберігання даних високої доступності, розроблена для сучасних Kubernetes та bare-metal середовищ. Вона поєднує глобально сумісний API Amazon S3 зі стійкістю Peer-to-Peer (P2P) мереж та надійністю файлової системи ZFS.

## Основні можливості

* **Сумісність з S3 (AWS Signature V4):** Повна сумісність зі стандартними клієнтами S3 (Boto3, AWS CLI, SDK). Підтримується `Multipart Upload` та стандартні політики доступу (ACL).
* **P2P Архітектура (libp2p):** Відсутня єдина точка відмови. Використовується mDNS/DHT для автовиявлення нод та Gossip CRDT для миттєвої синхронізації метаданих між усіма вузлами кластера.
* **Об'єкти як Merkle DAG:** Файли більше не є монолітними блоками. Вони нарізаються на чанки змінного розміру залежно від контенту (FastCDC), хешуються через BLAKE3 і формують орієнтований ациклічний граф (Merkle DAG), знімаючи будь-які ліміти на розмір файлів.
* **Глобальна дедуплікація:** Однакові частини різних файлів (чанки) зберігаються фізично лише один раз, що кардинально економить дисковий простір.
* **Zero-Trust Шифрування:** Для приватних бакетів чанки шифруються локально алгоритмом AES-GCM ключем, згенерованим з вашого AWS Secret Key через Argon2 *ще до того*, як вони покинуть ваш комп'ютер.
* **Erasure Coding (Reed-Solomon):** Підтримка EC для економії дискового простору при збереженні надійності. Параметри N+M конфігуруються на рівні бакета.
* **Інтеграція з Kubernetes CSI:** Працює як провайдер постійних томів (Persistent Volumes). Дозволяє напряму монтувати S3-сховище всередину Pod-ів через FUSE як звичайну теку.
* **ZFS Backend:** Локальні чанки зберігаються на ZFS, що автоматично додає стиснення "на льоту" (LZ4/ZSTD) та захист від тихої деградації дисків (Bitrot).
* **Self-Healing:** Автоматичне відновлення пошкоджених або загублених чанків через Scanner + Rebuilder демони.

## Швидкий старт

### Docker (рекомендовано)
```bash
docker build -t s32p .
docker run -d --name s32p-node \
  -e S32P_BOOTSTRAP_TOKEN=мій-секрет-кластера \
  -e S32P_ZFS_POOL=tank/s32p \
  -p 9000:9000 -p 4001:4001 \
  --privileged \
  s32p
```

### Зі сирцевого коду
```bash
go build -o s32p ./cmd/s32p
S32P_BOOTSTRAP_TOKEN=мій-секрет-кластера ./s32p
```

### Використовуйте AWS CLI для взаємодії
```bash
aws --endpoint-url http://localhost:9000 s3 mb s3://mybucket
aws --endpoint-url http://localhost:9000 s3 cp myfile.txt s3://mybucket/
aws --endpoint-url http://localhost:9000 s3 ls s3://mybucket/
```

