package modelproof

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Large snapshots are decoded by several independent checks. Give the
// kernel a candidate normal form once. It still proves equality against
// originalFiles rawInput roots, *including* all unknown fields, ordering
// and source locations. Failure to construct a hint uses the direct proof.
const fileWitnessThreshold = 128 << 10

func fileWitnesses(raw []byte, roots map[string]bool) string {
	var files []string
	err := wireFields(raw, func(n protowire.Number, _ protowire.Type, field []byte) error {
		b, err := block(field)
		if err != nil || n != 1 {
			return fmt.Errorf("invalid file block")
		}
		var f descriptorpb.FileDescriptorProto
		if err = proto.Unmarshal(b, &f); err != nil {
			return err
		}
		owned := roots[f.GetName()]
		fields, err := fieldWitnesses(b)
		if err != nil {
			return err
		}
		var comments []string
		if owned {
			comments, err = enumComments(b)
			if err != nil {
				return err
			}
		}
		files = append(files, fmt.Sprintf("⟨%s,%s,%s,%d,%t,%s,[%s]⟩", literal(f.GetName()),
			literal(f.GetPackage()), literal(f.GetSyntax()), int32(f.GetEdition()), owned, fields,
			strings.Join(comments, ",")))
		return nil
	})
	if err != nil || len(files) == 0 {
		return ""
	}
	return "[" + strings.Join(files, ",\n  ") + "]"
}

// Retain the actual wire record of each location. Re-marshalling would
// change packed fields or reorder tags in the original descriptor.
func enumComments(file []byte) ([]string, error) {
	var rows []string
	err := wireFields(file, func(n protowire.Number, _ protowire.Type, field []byte) error {
		if n != 9 {
			return nil
		}
		info, err := block(field)
		if err != nil {
			return err
		}
		return wireFields(info, func(tag protowire.Number, _ protowire.Type, loc []byte) error {
			if tag != 1 {
				return nil
			}
			row, err := enumLocation(loc)
			if row != "" && err == nil {
				rows = append(rows, row)
			}
			return err
		})
	})
	return rows, err
}

func enumLocation(loc []byte) (string, error) {
	b, err := block(loc)
	if err != nil {
		return "", err
	}
	var row descriptorpb.SourceCodeInfo_Location
	if err = proto.Unmarshal(b, &row); err != nil {
		return "", err
	}
	if row.LeadingComments == nil || len(row.Path) != 4 || row.Path[0] != 5 || row.Path[2] != 2 {
		return "", nil
	}
	return fieldWitnesses(b)
}

func fieldWitnesses(b []byte) (string, error) {
	var fields []string
	err := wireFields(b, func(n protowire.Number, t protowire.Type, raw []byte) error {
		_, _, off := protowire.ConsumeTag(raw)
		switch t {
		case protowire.VarintType:
			v, _ := protowire.ConsumeVarint(raw[off:])
			fields = append(fields, fmt.Sprintf(".int %d %d", n, v))
		case protowire.BytesType:
			part, err := block(raw)
			if err != nil {
				return err
			}
			var bytes string
			if len(part) > numeralBytes {
				bytes = "(" + binarySnapshot(part) + ")"
			} else {
				bytes = binaryField(part)
			}
			fields = append(fields, fmt.Sprintf(".block %d %s", n, bytes))
		case protowire.Fixed32Type:
			v, _ := protowire.ConsumeFixed32(raw[off:])
			fields = append(fields, fmt.Sprintf(".fixed %d 4 %d", n, v))
		case protowire.Fixed64Type:
			v, _ := protowire.ConsumeFixed64(raw[off:])
			fields = append(fields, fmt.Sprintf(".fixed %d 8 %d", n, v))
		default:
			return fmt.Errorf("unsupported witness wire type %d", t)
		}
		return nil
	})
	return "[" + strings.Join(fields, ",\n    ") + "]", err
}
