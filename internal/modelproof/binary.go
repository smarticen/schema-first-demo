package modelproof

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

const numeralBytes = 2048

// The complete byte tape is independent of wireFields, decoded messages,
// and the application IR. Bound numeral sizes so the Lean elaborator and
// independent export checkers do not need to parse a single huge literal.
func binarySnapshot(b []byte) string {
	var parts []string
	for part := range slices.Chunk(b, numeralBytes) {
		parts = append(parts, binaryField(part))
	}
	return "Protobuf.Bytes.join [" + strings.Join(parts, ",\n  ") + "]"
}

// Keep original field bytes, including tag, type, length and zeroes. Lean
// reads the message bodies itself. No field of a service, method, option,
// message, or enum is projected through the Go model in this path.
func binaryField(b []byte) string {
	little := slices.Clone(b)
	slices.Reverse(little)
	return fmt.Sprintf("⟨%d,0x%s⟩", len(b), new(big.Int).SetBytes(little).Text(16))
}

func wireFields(raw []byte, visit func(protowire.Number, protowire.Type, []byte) error) error {
	for len(raw) > 0 {
		tag, kind, n := protowire.ConsumeField(raw)
		if n < 0 {
			return protowire.ParseError(n)
		}
		if err := visit(tag, kind, raw[:n]); err != nil {
			return err
		}
		raw = raw[n:]
	}
	return nil
}

func block(field []byte) ([]byte, error) {
	_, typ, n := protowire.ConsumeTag(field)
	if n < 0 || typ != protowire.BytesType {
		return nil, fmt.Errorf("expected length-delimited descriptor field")
	}
	v, size := protowire.ConsumeBytes(field[n:])
	if size < 0 || n+size != len(field) {
		return nil, fmt.Errorf("invalid descriptor block")
	}
	return v, nil
}

// Large catalogs use untrusted service witnesses solely to bound the
// work per proof step. Lean checks the ordered packet list against its
// direct read of the entire FDS before accepting any chunk.
func servicePackets(raw []byte) ([]string, error) {
	var packets []string
	err := wireFields(raw, func(tag protowire.Number, _ protowire.Type, field []byte) error {
		if tag != 1 {
			return fmt.Errorf("unexpected FileDescriptorSet field %d", tag)
		}
		fd, err := block(field)
		if err != nil {
			return err
		}
		return wireFields(fd, func(n protowire.Number, _ protowire.Type, row []byte) error {
			if n != 6 {
				return nil
			}
			payload, err := block(row)
			if err == nil {
				packets = append(packets, binaryField(payload))
			}
			return err
		})
	})
	return packets, err
}
