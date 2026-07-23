package storage

import (
	"bytes"
	"encoding/binary"

	"github.com/klauspost/reedsolomon"
)

// P2PTopologyManager implements TopologyManager for chunk replication and sharding.
type P2PTopologyManager struct{}

func NewP2PTopologyManager() *P2PTopologyManager {
	return &P2PTopologyManager{}
}

func (t *P2PTopologyManager) Encode(chunk []byte, config TopologyConfig) ([][]byte, error) {
	if config.Policy == TopologyMirroring {
		if config.N <= 0 {
			return nil, ErrInvalidTopologyConfig
		}
		// Simply duplicate the chunk N times
		shards := make([][]byte, config.N)
		for i := 0; i < config.N; i++ {
			shards[i] = chunk
		}
		return shards, nil
	}

	if config.Policy == TopologyErasureCoding {
		if config.N <= 0 || config.M <= 0 {
			return nil, ErrInvalidTopologyConfig
		}

		// Embed exact size as 4-byte header since Reed-Solomon pads data
		origSize := uint32(len(chunk))
		paddedLen := int(4 + origSize)
		// Pad data to be a multiple of config.N (required by reedsolomon.Split)
		if remainder := paddedLen % config.N; remainder != 0 {
			paddedLen += config.N - remainder
		}
		data := make([]byte, paddedLen)
		binary.LittleEndian.PutUint32(data[:4], origSize)
		copy(data[4:], chunk)

		enc, err := reedsolomon.New(config.N, config.M)
		if err != nil {
			return nil, err
		}

		shards, err := enc.Split(data)
		if err != nil {
			return nil, err
		}

		if err := enc.Encode(shards); err != nil {
			return nil, err
		}

		return shards, nil
	}

	return nil, ErrInvalidTopologyConfig
}

func (t *P2PTopologyManager) Decode(shards [][]byte, config TopologyConfig) ([]byte, error) {
	if len(shards) == 0 {
		return nil, ErrDecodeFailed
	}

	if config.Policy == TopologyMirroring {
		// For mirroring, we just need one valid healthy shard
		for _, shard := range shards {
			if len(shard) > 0 {
				return shard, nil
			}
		}
		return nil, ErrDecodeFailed
	}

	if config.Policy == TopologyErasureCoding {
		if config.N <= 0 || config.M <= 0 {
			return nil, ErrInvalidTopologyConfig
		}

		enc, err := reedsolomon.New(config.N, config.M)
		if err != nil {
			return nil, err
		}

		err = enc.Reconstruct(shards)
		if err != nil {
			return nil, ErrDecodeFailed
		}

		// Extract the original data length
		var buf bytes.Buffer
		err = enc.Join(&buf, shards, len(shards[0])*config.N)
		if err != nil {
			return nil, err
		}

		fullData := buf.Bytes()
		if len(fullData) < 4 {
			return nil, ErrDecodeFailed
		}

		origSize := binary.LittleEndian.Uint32(fullData[:4])
		if len(fullData) < int(4+origSize) {
			return nil, ErrDecodeFailed
		}

		return fullData[4 : 4+origSize], nil
	}

	return nil, ErrInvalidTopologyConfig
}
