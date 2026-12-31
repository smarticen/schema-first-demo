package biz

import (
	"strconv"
	"strings"

	"example.com/wiki/internal/domain"
	"example.com/wiki/internal/ingest"
)

func (snap Snapshot) Section(anchor string) (string, error) {
	if anchor == "" {
		return snap.Content, nil
	}
	if name, ok := strings.CutPrefix(anchor, "field/"); ok {
		return snap.field(name)
	}
	if position, err := strconv.Atoi(strings.TrimPrefix(anchor, "p")); err == nil && strings.HasPrefix(anchor, "p") {
		parts := paragraphs(snap.Content)
		if position < 1 || position > len(parts) {
			return "", domain.ErrSourceNotFound
		}
		return parts[position-1], nil
	}
	if len(snap.Locations) > 0 {
		text, _ := snap.locate(anchor)
		if text != "" {
			return text, nil
		}
	}
	return snap.heading(anchor)
}

func (snap Snapshot) field(name string) (string, error) {
	docs, err := snap.routes()
	if err != nil {
		return "", err
	}
	for _, doc := range docs {
		values, err := inputFields(doc)
		if err != nil {
			return "", err
		}
		for k, v := range values {
			if doc.fieldAnchor(k) == "field/"+name && v != "" {
				return v, nil
			}
		}
	}
	return "", domain.ErrSourceNotFound
}

func (s Snapshot) locate(anchor string) (string, []string) {
	var text, ids []string
	parts := paragraphs(s.Content)
	for i, key := range s.Locations {
		if i >= len(parts) {
			break
		}
		if v := ingest.Locate(parts[i], key, anchor); v != "" {
			text = append(text, v)
			ids = append(ids, s.mediaRefs("p"+strconv.Itoa(i+1))...)
		}
	}
	return strings.Join(text, "\n"), ids
}
