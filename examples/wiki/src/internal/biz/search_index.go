package biz

import (
	"context"
	"encoding/binary"
	"math"
	"math/bits"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	ops "example.com/wiki/gen/operations"
	gen "example.com/wiki/internal/biz"
	queries "example.com/wiki/internal/queries"
)

// One index unit is one evidence-bearing entry or raw paragraph. Titles
// can match, but a search result can never outrun its entry's scope.
type fragment struct {
	Title string
	Entry *entry
}
type indexTarget struct {
	space, channel, subject, cursor, title string
}

func (target indexTarget) add(ctx context.Context, db gen.Statements, item *entry, visuals [][]byte) error {
	payload := definitionJSON(fragment{target.title, item})
	var image []byte
	if len(visuals) > 0 {
		image = visuals[0]
	}
	row, err := db.Q(ctx).NewFragment(ctx, queries.NewFragmentParams{
		SpaceID: target.space,
		Channel: target.channel,
		Subject: target.subject,
		Item:    item.Id,
		Cursor:  target.cursor,
		Payload: string(payload),
		Visual:  image,
	})
	if err != nil {
		return err
	}
	for i, extra := range visuals {
		if i == 0 {
			continue
		}
		if err = db.Q(ctx).NewVisual(ctx, queries.NewVisualParams{
			ChunkID:  row,
			AssetRef: item.MediaRefs[i],
			Visual:   extra,
		}); err != nil {
			return err
		}
	}
	return db.Q(ctx).NewTerms(ctx, queries.NewTermsParams{
		Rowid:    row,
		Title:    terms(target.title, false),
		Fragment: terms(item.Text, false),
	})
}

func indexDraft(ctx context.Context, db gen.Statements, space string, s Snapshot) error {
	if err := ops.SpaceID(space).ClearRawSearch(ctx, db.Q(ctx), s.ID); err != nil {
		return err
	}
	if strings.TrimSpace(s.Content) == "" {
		return nil
	}
	target := indexTarget{space, "raw", s.ID, s.Cursor, s.Name}
	pieces := paragraphs(s.Content)
	for i, text := range pieces {
		anchor := "p" + strconv.Itoa(i+1)
		ref := s.ID + "@" + s.Cursor + "#" + anchor
		item := &entry{Id: anchor, Text: text, Evidence: []string{ref}, Quality: "raw"}
		item.MediaRefs = s.paragraphMedia(anchor, text)
		var visual [][]byte
		for _, ref := range item.MediaRefs {
			id, _, _ := splitRef(ref)
			img, err := s.imageAt(ctx, db, id)
			if err != nil {
				return err
			}
			vec, err := img.Vector()
			if err != nil {
				return err
			}
			visual = append(visual, encodeVector(vec))
		}
		if err := target.add(ctx, db, item, visual); err != nil {
			return err
		}
	}
	return nil
}

func encodeVector(values []float64) []byte {
	result := make([]byte, len(values)*4)
	for i, value := range values {
		binary.LittleEndian.PutUint32(result[i*4:], math.Float32bits(float32(value)))
	}
	return result
}
func decodeVector(blob []byte) []float64 {
	values := make([]float64, len(blob)/4)
	for i := range values {
		values[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:])))
	}
	return values
}

var identifier = regexp.MustCompile(`(?i)[a-z0-9]+(?:[_.:/-][a-z0-9]+)+`)

// strength requires at least one full code whenever a query contains
// identifiers. If there is only one, its token sequence must be present in
// the title or fragment. Substring matching here intentionally overmatches
// punctuation and suffixes. The original text still determines the score.
// Multiple identifiers retain OR recall, as do non-lexical signals.
func identifierTerms(text string) string {
	codes := identifier.FindAllString(normalized(text), 2)
	if len(codes) != 1 {
		return ""
	}
	return terms(codes[0], false)
}

// A two-part identifier can have no complete lexeme on either side of
// its punctuation (αERR_01β). The final component still begins a token.
// Keep one prefix probe per component, even past the ordinary term cap.
// lexicalMatch.strength independently checks the whole original code.
func identifierSuffixes(text string) []string {
	var suffixes []string
	for _, code := range identifier.FindAllString(normalized(text), -1) {
		part := code[strings.LastIndexAny(code, "_.:/-")+1:]
		if !slices.Contains(suffixes, part) {
			suffixes = append(suffixes, part)
		}
	}
	return suffixes
}

// The punctuation around every interior word guarantees a token
// boundary. The last word may have a Unicode suffix, and the first can
// have a Unicode prefix. Requiring exact tokens at either outer edge
// would lose valid identifiers such as αERR_DEMO_01β.
func identifierMatch(code string) string {
	_, tail, ok := strings.Cut(code, " ")
	if !ok {
		return terms(code, true)
	}
	words := strings.Fields(tail)
	words = words[max(0, len(words)-64):]
	for i, word := range words {
		words[i] = `"` + word + `"`
	}
	return strings.Join(words, " AND ") + "*"
}

// SQLite's unicode61 splits on punctuation but treats a Han sentence as
// a single token. Supply overlapping bigrams, retaining single characters
// for one-character queries. Only tokens enter MATCH, never FTS syntax.
func terms(text string, query bool) string {
	if !query {
		return strings.Join(tokenize(text, false), " ")
	}
	words := queryWords(text)
	for i, word := range words {
		words[i] = `"` + word + `"`
	}
	for _, suffix := range identifierSuffixes(text) {
		words = append(words, `"`+suffix+`"*`)
	}
	return strings.Join(words, " OR ")
}

func tokenize(text string, query bool) []string {
	var chunks []string
	emit := func(word string) {
		if word != "" {
			chunks = append(chunks, word)
		}
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), separator) {
		splitTerms(word, query, emit)
	}
	return chunks
}

func queryWords(text string) []string {
	words := tokenize(text, true)
	return words[:min(64, len(words))]
}

// One bit per query term, shared by all hits. Duplicate terms contribute
// once per field, regardless of how frequently they occur in the corpus.
type localTerms map[string]uint64

func rankTerms(text string) localTerms {
	words := queryWords(text)
	targets := make(localTerms, len(words))
	for i, word := range words {
		targets[word] = uint64(1) << i
	}
	return targets
}

func (terms localTerms) count(text string) int {
	var seen uint64
	for word := range strings.FieldsSeq(text) {
		seen |= terms[word]
	}
	return bits.OnesCount64(seen)
}

// Global FTS5 BM25 document frequencies would leak changes in another
// space through the ranking. Score only this hit's weighted fields.
func (terms localTerms) rank(title, body string) float64 {
	score := float64(terms.count(title)*3 + terms.count(body))
	// unicode61 may have matched an equivalent unaccented query.
	return max(score/(1+score), 0.001)
}
func separator(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }
func eastAsian(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}
func splitTerms(word string, query bool, emit func(string)) {
	start := 0
	var prev rune
	for i, r := range word {
		if eastAsian(r) {
			emit(word[start:i])
			if prev != 0 {
				emit(string([]rune{prev, r}))
			}
			start = i + utf8.RuneLen(r)
			next, _ := utf8.DecodeRuneInString(word[start:])
			if !query || prev == 0 && !eastAsian(next) {
				emit(string(r))
			}
			prev = r
			continue
		}
		prev = 0
	}
	emit(word[start:])
}
