package segment

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"syscall"

	"github.com/Shreyas9468/gosearch/internal/index"
)

var termsMagic = []byte("GOSTERM1")

type Metadata struct {
	Version     int    `json:"version"`
	BaseDocID   uint64 `json:"base_doc_id"`
	NumDocs     uint32 `json:"num_docs"`
	TotalDocLen uint64 `json:"total_doc_len"`
}

type postingRef struct {
	Offset uint64
	Count  uint32
}

type ScoredPosting struct {
	DocID uint32
	Score float32
}
type ScoredPostingCursor struct {
	data    []byte
	count   uint32
	pos     uint32
	numDocs uint32
}

type termEntry struct {
	Term   string
	Offset uint64
	Count  uint32
}

type Reader struct {
	Meta Metadata

	terms map[string]postingRef

	postingsFile *os.File
	postingsMap  []byte

	docsFile    *os.File
	offsetsFile *os.File

	docLengths []uint32
}

// Write serializes an in-memory index into a new segment directory.
//
// Posting DocIDs remain local to the segment.
// BaseDocID maps those local IDs to globally unique IDs.
func Write(
	dir string,
	idx *index.Index,
	baseDocID uint64,
) error {

	if idx == nil {
		return fmt.Errorf("nil index")
	}

	if idx.NumDocs == 0 {
		return fmt.Errorf("cannot write an empty segment")
	}

	if len(idx.Documents) != int(idx.NumDocs) ||
		len(idx.DocLengths) != int(idx.NumDocs) {
		return fmt.Errorf("inconsistent index document metadata")
	}

	maxUint32 := uint64(math.MaxUint32)

	if baseDocID > maxUint32 ||
		uint64(idx.NumDocs-1) > maxUint32-baseDocID {
		return fmt.Errorf("global document IDs exceed uint32")
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	parent := filepath.Dir(absDir)

	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}

	if _, err := os.Stat(absDir); err == nil {
		return fmt.Errorf("segment already exists: %s", absDir)
	} else if !os.IsNotExist(err) {
		return err
	}

	// Write to a temporary directory first.
	// Publish it only after all files have been written.
	tmpDir, err := os.MkdirTemp(
		parent,
		filepath.Base(absDir)+".tmp-*",
	)
	if err != nil {
		return err
	}

	published := false

	defer func() {
		if !published {
			os.RemoveAll(tmpDir)
		}
	}()

	meta := Metadata{
		Version:     1,
		BaseDocID:   baseDocID,
		NumDocs:     idx.NumDocs,
		TotalDocLen: idx.TotalDocLen,
	}

	if err := writeSegmentFiles(tmpDir, idx, meta); err != nil {
		return err
	}

	if err := os.Rename(tmpDir, absDir); err != nil {
		return err
	}

	published = true
	return nil
}

func writeSegmentFiles(
	dir string,
	idx *index.Index,
	meta Metadata,
) (err error) {

	var files []*os.File

	defer func() {
		for _, f := range files {
			if closeErr := f.Close(); err == nil && closeErr != nil {
				err = closeErr
			}
		}
	}()

	createFile := func(name string) (*os.File, error) {
		f, e := os.Create(filepath.Join(dir, name))
		if e == nil {
			files = append(files, f)
		}
		return f, e
	}

	postingsFile, err := createFile("postings.bin")
	if err != nil {
		return err
	}

	docsFile, err := createFile("docs.bin")
	if err != nil {
		return err
	}

	offsetsFile, err := createFile("doc_offsets.bin")
	if err != nil {
		return err
	}

	lengthsFile, err := createFile("doc_lengths.bin")
	if err != nil {
		return err
	}

	// Buffer large file writes.
	postingsWriter := bufio.NewWriterSize(postingsFile, 1<<20)
	docsWriter := bufio.NewWriterSize(docsFile, 1<<20)
	offsetsWriter := bufio.NewWriterSize(offsetsFile, 64<<10)
	lengthsWriter := bufio.NewWriterSize(lengthsFile, 64<<10)

	// --------------------------------------------
	// 1. Write postings.
	// --------------------------------------------

	terms := make([]string, 0, len(idx.Postings))

	for term := range idx.Postings {
		terms = append(terms, term)
	}

	sort.Strings(terms)

	if uint64(len(terms)) > math.MaxUint32 {
		return fmt.Errorf("too many terms")
	}

	entries := make([]termEntry, 0, len(terms))

	var postingsOffset uint64

	for _, term := range terms {

		list := idx.Postings[term]

		if len(list) == 0 || uint64(len(list)) > math.MaxUint32 {
			return fmt.Errorf("invalid posting list for %q", term)
		}

		entries = append(entries, termEntry{
			Term:   term,
			Offset: postingsOffset,
			Count:  uint32(len(list)),
		})

		var previousID uint32

		for i, p := range list {

			if p.DocID >= idx.NumDocs || p.TF == 0 {
				return fmt.Errorf("invalid posting for %q", term)
			}

			if i > 0 && p.DocID <= previousID {
				return fmt.Errorf("unsorted posting list for %q", term)
			}

			if err := writeUint32(postingsWriter, p.DocID); err != nil {
				return err
			}

			if err := writeUint32(postingsWriter, p.TF); err != nil {
				return err
			}

			previousID = p.DocID
			postingsOffset += 8
		}
	}

	if err := postingsWriter.Flush(); err != nil {
		return err
	}

	// --------------------------------------------
	// 2. Write term dictionary.
	// --------------------------------------------

	termsFile, err := createFile("terms.bin")
	if err != nil {
		return err
	}

	termsWriter := bufio.NewWriterSize(termsFile, 64<<10)

	if err := writeBytes(termsWriter, termsMagic); err != nil {
		return err
	}

	if err := writeUint32(termsWriter, uint32(len(entries))); err != nil {
		return err
	}

	for _, entry := range entries {

		if len(entry.Term) == 0 ||
			uint64(len(entry.Term)) > math.MaxUint32 {
			return fmt.Errorf("invalid term")
		}

		if err := writeUint32(
			termsWriter,
			uint32(len(entry.Term)),
		); err != nil {
			return err
		}

		if err := writeBytes(
			termsWriter,
			[]byte(entry.Term),
		); err != nil {
			return err
		}

		if err := writeUint64(
			termsWriter,
			entry.Offset,
		); err != nil {
			return err
		}

		if err := writeUint32(
			termsWriter,
			entry.Count,
		); err != nil {
			return err
		}
	}

	if err := termsWriter.Flush(); err != nil {
		return err
	}

	// --------------------------------------------
	// 3. Write document data.
	// --------------------------------------------

	var docsOffset uint64
	var totalDocLen uint64

	for i, doc := range idx.Documents {

		if doc.ID != uint32(i) {
			return fmt.Errorf("unexpected document ID at position %d", i)
		}

		docLen := idx.DocLengths[i]
		totalDocLen += uint64(docLen)

		if uint64(len(doc.ExternalID)) > math.MaxUint32 ||
			uint64(len(doc.Text)) > math.MaxUint32 {
			return fmt.Errorf("document too large")
		}

		if err := writeUint64(
			offsetsWriter,
			docsOffset,
		); err != nil {
			return err
		}

		if err := writeUint32(lengthsWriter, docLen); err != nil {
			return err
		}

		idLen := uint32(len(doc.ExternalID))
		textLen := uint32(len(doc.Text))

		if err := writeUint32(docsWriter, idLen); err != nil {
			return err
		}

		if err := writeUint32(docsWriter, textLen); err != nil {
			return err
		}

		if err := writeBytes(
			docsWriter,
			[]byte(doc.ExternalID),
		); err != nil {
			return err
		}

		if err := writeBytes(
			docsWriter,
			[]byte(doc.Text),
		); err != nil {
			return err
		}

		docsOffset += 8 + uint64(idLen) + uint64(textLen)
	}

	if totalDocLen != idx.TotalDocLen {
		return fmt.Errorf("document length statistics mismatch")
	}

	// --------------------------------------------
	// 4. Flush all buffered data.
	// --------------------------------------------

	writers := []*bufio.Writer{
		postingsWriter,
		docsWriter,
		offsetsWriter,
		lengthsWriter,
	}

	for _, w := range writers {
		if err := w.Flush(); err != nil {
			return err
		}
	}

	// --------------------------------------------
	// 5. Sync files to disk.
	// --------------------------------------------

	for _, f := range files {
		if err := f.Sync(); err != nil {
			return err
		}
	}

	// --------------------------------------------
	// 6. Write metadata last.
	// --------------------------------------------

	meta.TotalDocLen = totalDocLen

	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(
		filepath.Join(dir, "meta.json"),
		metaBytes,
		0644,
	)
}
func writeBytes(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}

	return nil
}

func writeUint32(w io.Writer, value uint32) error {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], value)
	return writeBytes(w, buf[:])
}

func writeUint64(w io.Writer, value uint64) error {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], value)
	return writeBytes(w, buf[:])
}

func Open(dir string) (*Reader, error) {

	metaBytes, err := os.ReadFile(
		filepath.Join(dir, "meta.json"),
	)
	if err != nil {
		return nil, err
	}

	var meta Metadata

	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, err
	}

	if (meta.Version != 1 && meta.Version != 2) ||
		meta.NumDocs == 0 {
		return nil, fmt.Errorf("unsupported or invalid segment metadata")
	}

	maxUint32 := uint64(math.MaxUint32)

	if meta.BaseDocID > maxUint32 ||
		uint64(meta.NumDocs-1) > maxUint32-meta.BaseDocID {
		return nil, fmt.Errorf("invalid global document ID range")
	}

	postingsPath := filepath.Join(dir, "postings.bin")

	postingsInfo, err := os.Stat(postingsPath)
	if err != nil {
		return nil, err
	}

	terms, err := loadTerms(
		filepath.Join(dir, "terms.bin"),
		uint64(postingsInfo.Size()),
	)
	if err != nil {
		return nil, err
	}

	lengthsPath := filepath.Join(dir, "doc_lengths.bin")

	lengthsBytes, err := os.ReadFile(lengthsPath)
	if err != nil {
		return nil, err
	}

	expectedLengths := uint64(meta.NumDocs) * 4

	if uint64(len(lengthsBytes)) != expectedLengths {
		return nil, fmt.Errorf("invalid document lengths file")
	}

	docLengths := make([]uint32, meta.NumDocs)

	for i := range docLengths {
		start := i * 4
		docLengths[i] = binary.LittleEndian.Uint32(
			lengthsBytes[start : start+4],
		)
	}

	offsetsPath := filepath.Join(dir, "doc_offsets.bin")

	offsetsInfo, err := os.Stat(offsetsPath)
	if err != nil {
		return nil, err
	}

	expectedOffsets := int64(meta.NumDocs) * 8

	if offsetsInfo.Size() != expectedOffsets {
		return nil, fmt.Errorf("invalid document offsets file")
	}

	postingsFile, err := os.Open(postingsPath)
	if err != nil {
		return nil, err
	}

	// Map postings.bin into virtual memory (read-only).
	var postingsMap []byte

	if postingsInfo.Size() > 0 {
		maxInt := uint64(^uint(0) >> 1)

		if uint64(postingsInfo.Size()) > maxInt {
			postingsFile.Close()
			return nil, fmt.Errorf("postings file too large to map")
		}

		postingsMap, err = syscall.Mmap(
			int(postingsFile.Fd()),
			0,
			int(postingsInfo.Size()),
			syscall.PROT_READ,
			syscall.MAP_SHARED,
		)

		if err != nil {
			postingsFile.Close()
			return nil, fmt.Errorf("map postings file: %w", err)
		}
	}

	docsFile, err := os.Open(
		filepath.Join(dir, "docs.bin"),
	)
	if err != nil {
		if len(postingsMap) > 0 {
			_ = syscall.Munmap(postingsMap)
		}
		_ = postingsFile.Close()
		return nil, err
	}

	offsetsFile, err := os.Open(offsetsPath)
	if err != nil {
		if len(postingsMap) > 0 {
			_ = syscall.Munmap(postingsMap)
		}
		_ = postingsFile.Close()
		_ = docsFile.Close()
		return nil, err
	}

	return &Reader{
		Meta:         meta,
		terms:        terms,
		postingsFile: postingsFile,
		postingsMap:  postingsMap,
		docsFile:     docsFile,
		offsetsFile:  offsetsFile,
		docLengths:   docLengths,
	}, nil
}

func loadTerms(
	path string,
	postingsSize uint64,
) (map[string]postingRef, error) {

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	reader := bytes.NewReader(data)

	magic := make([]byte, len(termsMagic))

	if _, err := io.ReadFull(reader, magic); err != nil {
		return nil, err
	}

	if !bytes.Equal(magic, termsMagic) {
		return nil, fmt.Errorf("invalid terms file magic")
	}

	termCount, err := readUint32(reader)
	if err != nil {
		return nil, err
	}

	if termCount > 10_000_000 {
		return nil, fmt.Errorf("unreasonable term count")
	}

	terms := make(map[string]postingRef, termCount)

	for i := uint32(0); i < termCount; i++ {

		termLen, err := readUint32(reader)
		if err != nil {
			return nil, err
		}

		if termLen == 0 || termLen > 1<<20 {
			return nil, fmt.Errorf("invalid term length")
		}

		termBytes := make([]byte, int(termLen))

		if _, err := io.ReadFull(reader, termBytes); err != nil {
			return nil, err
		}

		offset, err := readUint64(reader)
		if err != nil {
			return nil, err
		}

		count, err := readUint32(reader)
		if err != nil {
			return nil, err
		}

		if count == 0 {
			return nil, fmt.Errorf("empty posting list")
		}

		requiredBytes := uint64(count) * 8

		if offset > postingsSize ||
			requiredBytes > postingsSize-offset {
			return nil, fmt.Errorf(
				"posting offset outside file for term %q",
				string(termBytes),
			)
		}

		if _, exists := terms[string(termBytes)]; exists {
			return nil, fmt.Errorf("duplicate term")
		}

		terms[string(termBytes)] = postingRef{
			Offset: offset,
			Count:  count,
		}
	}

	if reader.Len() != 0 {
		return nil, fmt.Errorf("unexpected trailing bytes in terms file")
	}

	return terms, nil
}

func readUint32(r io.Reader) (uint32, error) {
	var buf [4]byte

	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return 0, err
	}

	return binary.LittleEndian.Uint32(buf[:]), nil
}

func readUint64(r io.Reader) (uint64, error) {
	var buf [8]byte

	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return 0, err
	}

	return binary.LittleEndian.Uint64(buf[:]), nil
}

// PostingList reads one term's postings from disk.
func (r *Reader) PostingList(
	term string,
) ([]index.Posting, error) {

	if r.Meta.Version != 1 {
		return nil, fmt.Errorf(
			"PostingList cannot read scored segment version %d",
			r.Meta.Version,
		)
	}

	ref, exists := r.terms[term]

	if !exists {
		return nil, nil
	}

	size := uint64(ref.Count) * 8
	maxInt := uint64(^uint(0) >> 1)

	if size > maxInt {
		return nil, fmt.Errorf("posting list too large")
	}

	// Access the required posting range directly from mapped memory.
	mappedSize := uint64(len(r.postingsMap))

	if ref.Offset > mappedSize ||
		size > mappedSize-ref.Offset {
		return nil, fmt.Errorf("posting range outside mapped file")
	}

	start := int(ref.Offset)
	end := start + int(size)

	data := r.postingsMap[start:end]

	postings := make([]index.Posting, ref.Count)

	for i := range postings {

		start := i * 8

		docID := binary.LittleEndian.Uint32(
			data[start : start+4],
		)

		tf := binary.LittleEndian.Uint32(
			data[start+4 : start+8],
		)

		if docID >= r.Meta.NumDocs || tf == 0 {
			return nil, fmt.Errorf("corrupt posting")
		}

		if i > 0 && docID <= postings[i-1].DocID {
			return nil, fmt.Errorf("unsorted posting list")
		}

		postings[i] = index.Posting{
			DocID: docID,
			TF:    tf,
		}
	}

	return postings, nil
}

// ScoredPostingList reads precomputed BM25 contributions.
func (r *Reader) ScoredPostingList(
	term string,
) ([]ScoredPosting, error) {

	if r.Meta.Version != 2 {
		return nil, fmt.Errorf(
			"ScoredPostingList requires segment version 2",
		)
	}

	ref, exists := r.terms[term]
	if !exists {
		return nil, nil
	}

	size := uint64(ref.Count) * 8
	mappedSize := uint64(len(r.postingsMap))

	if ref.Offset > mappedSize ||
		size > mappedSize-ref.Offset {
		return nil, fmt.Errorf(
			"posting range outside mapped file",
		)
	}

	start := int(ref.Offset)
	data := r.postingsMap[start : start+int(size)]

	postings := make([]ScoredPosting, ref.Count)

	for i := range postings {

		pos := i * 8

		docID := binary.LittleEndian.Uint32(
			data[pos : pos+4],
		)

		scoreBits := binary.LittleEndian.Uint32(
			data[pos+4 : pos+8],
		)

		score := math.Float32frombits(scoreBits)

		if docID >= r.Meta.NumDocs ||
			math.IsNaN(float64(score)) ||
			math.IsInf(float64(score), 0) ||
			score < 0 {
			return nil, fmt.Errorf("corrupt scored posting")
		}

		if i > 0 && docID <= postings[i-1].DocID {
			return nil, fmt.Errorf("unsorted posting list")
		}

		postings[i] = ScoredPosting{
			DocID: docID,
			Score: score,
		}
	}

	return postings, nil
}

// NewScoredPostingCursor creates a cursor without decoding
// the complete posting list into a Go slice.
func (r *Reader) NewScoredPostingCursor(
	term string,
) (*ScoredPostingCursor, error) {

	if r.Meta.Version != 2 {
		return nil, fmt.Errorf("cursor requires V2 segment")
	}

	ref, exists := r.terms[term]

	if !exists {
		return &ScoredPostingCursor{
			numDocs: r.Meta.NumDocs,
		}, nil
	}

	size := uint64(ref.Count) * 8
	mappedSize := uint64(len(r.postingsMap))

	if ref.Offset > mappedSize ||
		size > mappedSize-ref.Offset {
		return nil, fmt.Errorf("posting range outside mapped file")
	}

	start := int(ref.Offset)
	end := start + int(size)

	return &ScoredPostingCursor{
		data:    r.postingsMap[start:end],
		count:   ref.Count,
		numDocs: r.Meta.NumDocs,
	}, nil
}

// Current returns the posting at the current cursor position.
func (c *ScoredPostingCursor) Current() (
	ScoredPosting,
	bool,
	error,
) {
	if c == nil || c.pos >= c.count {
		return ScoredPosting{}, false, nil
	}

	pos := int(c.pos) * 8

	docID := binary.LittleEndian.Uint32(
		c.data[pos : pos+4],
	)

	bits := binary.LittleEndian.Uint32(
		c.data[pos+4 : pos+8],
	)

	score := math.Float32frombits(bits)

	if docID >= c.numDocs ||
		math.IsNaN(float64(score)) ||
		math.IsInf(float64(score), 0) ||
		score < 0 {
		return ScoredPosting{}, false,
			fmt.Errorf("corrupt scored posting")
	}

	return ScoredPosting{
		DocID: docID,
		Score: score,
	}, true, nil
}

// Next moves to the following posting.
func (c *ScoredPostingCursor) Next() {
	if c != nil && c.pos < c.count {
		c.pos++
	}
}

// Advance uses binary search to seek to the first
// posting whose DocID is >= target.
// Advance uses galloping search followed by binary search.
//
// First, it jumps exponentially through the posting list.
// Once it crosses the target, binary search finds the
// first document whose ID is >= target.
func (c *ScoredPostingCursor) Advance(target uint32) uint32 {
	if c == nil || c.pos >= c.count {
		return 0
	}

	originalPos := c.pos

	docIDAt := func(pos uint64) uint32 {
		offset := int(pos) * 8
		return binary.LittleEndian.Uint32(
			c.data[offset : offset+4],
		)
	}

	start := uint64(c.pos)

	if docIDAt(start) >= target {
		return 0
	}

	count := uint64(c.count)
	step := uint64(1)
	left := start + 1
	right := count

	// Galloping phase.
	for start+step < count {
		probe := start + step

		if docIDAt(probe) >= target {
			right = probe + 1
			break
		}

		left = probe + 1
		step *= 2
	}

	// Binary search phase.
	lo, hi := left, right

	for lo < hi {
		mid := lo + (hi-lo)/2

		if docIDAt(mid) < target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}

	c.pos = uint32(lo)

	return c.pos - originalPos
}

// Remaining returns the number of unread postings.
func (c *ScoredPostingCursor) Remaining() uint32 {
	if c == nil || c.pos >= c.count {
		return 0
	}

	return c.count - c.pos
}

// MaxScore returns a conservative upper bound for
// the BM25 contribution of a term in this segment.
func (r *Reader) MaxScore(term string) (float32, error) {

	if r.Meta.Version != 2 {
		return 0, fmt.Errorf("MaxScore requires V2 segment")
	}

	ref, exists := r.terms[term]
	if !exists {
		return 0, nil
	}

	size := uint64(ref.Count) * 8
	mappedSize := uint64(len(r.postingsMap))

	if ref.Offset > mappedSize ||
		size > mappedSize-ref.Offset {
		return 0, fmt.Errorf("posting range outside mapped file")
	}

	start := int(ref.Offset)
	data := r.postingsMap[start : start+int(size)]

	var maxScore float32
	var previousID uint32

	for i := uint32(0); i < ref.Count; i++ {

		pos := int(i) * 8

		docID := binary.LittleEndian.Uint32(
			data[pos : pos+4],
		)

		bits := binary.LittleEndian.Uint32(
			data[pos+4 : pos+8],
		)

		score := math.Float32frombits(bits)

		if docID >= r.Meta.NumDocs ||
			math.IsNaN(float64(score)) ||
			math.IsInf(float64(score), 0) ||
			score < 0 {
			return 0, fmt.Errorf("corrupt scored posting")
		}

		if i > 0 && docID <= previousID {
			return 0, fmt.Errorf("unsorted posting list")
		}

		if score > maxScore {
			maxScore = score
		}

		previousID = docID
	}

	// Round upward so the returned value remains a safe bound.
	if maxScore > 0 {
		maxScore = math.Nextafter32(
			maxScore,
			float32(math.Inf(1)),
		)
	}

	return maxScore, nil
}

// GetDocument retrieves the original passage using its local ID.
func (r *Reader) GetDocument(
	localID uint32,
) (index.Document, error) {

	if localID >= r.Meta.NumDocs {
		return index.Document{}, fmt.Errorf(
			"document ID %d outside segment",
			localID,
		)
	}

	var offsetBuf [8]byte

	n, err := r.offsetsFile.ReadAt(
		offsetBuf[:],
		int64(localID)*8,
	)

	if err != nil && err != io.EOF {
		return index.Document{}, err
	}

	if n != 8 {
		return index.Document{}, io.ErrUnexpectedEOF
	}

	offset := binary.LittleEndian.Uint64(offsetBuf[:])

	if offset > math.MaxInt64 {
		return index.Document{}, fmt.Errorf("invalid document offset")
	}

	var header [8]byte

	n, err = r.docsFile.ReadAt(header[:], int64(offset))

	if err != nil && err != io.EOF {
		return index.Document{}, err
	}

	if n != 8 {
		return index.Document{}, io.ErrUnexpectedEOF
	}

	externalIDLen := binary.LittleEndian.Uint32(header[:4])
	textLen := binary.LittleEndian.Uint32(header[4:])

	if externalIDLen > 1<<20 || textLen > 4<<20 {
		return index.Document{}, fmt.Errorf("invalid document size")
	}

	totalLen := uint64(externalIDLen) + uint64(textLen)

	data := make([]byte, int(totalLen))

	n, err = r.docsFile.ReadAt(data, int64(offset)+8)

	if err != nil && err != io.EOF {
		return index.Document{}, err
	}

	if n != len(data) {
		return index.Document{}, io.ErrUnexpectedEOF
	}

	externalID := string(data[:externalIDLen])
	text := string(data[externalIDLen:])

	return index.Document{
		ID:         uint32(r.Meta.BaseDocID) + localID,
		ExternalID: externalID,
		Text:       text,
	}, nil
}

// DocLength returns the document's token count.
func (r *Reader) DocLength(localID uint32) (uint32, error) {

	if localID >= r.Meta.NumDocs {
		return 0, fmt.Errorf("document ID outside segment")
	}

	return r.docLengths[localID], nil
}

func (r *Reader) Close() error {
	var firstErr error

	// Release the memory mapping first.
	if len(r.postingsMap) > 0 {
		if err := syscall.Munmap(r.postingsMap); err != nil {
			firstErr = err
		} else {
			r.postingsMap = nil
		}
	}

	files := []*os.File{
		r.postingsFile,
		r.docsFile,
		r.offsetsFile,
	}

	for _, f := range files {
		if f == nil {
			continue
		}

		if err := f.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

// DocFreq returns the number of documents containing a term
// in this segment.
func (r *Reader) DocFreq(term string) uint64 {
	ref, exists := r.terms[term]

	if !exists {
		return 0
	}

	return uint64(ref.Count)
}

// Terms returns all terms in sorted order.
func (r *Reader) Terms() []string {

	terms := make([]string, 0, len(r.terms))

	for term := range r.terms {
		terms = append(terms, term)
	}

	sort.Strings(terms)

	return terms
}
