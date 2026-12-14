package segment

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/index"
)

type ManifestSegment struct {
	Name        string `json:"name"`
	BaseDocID   uint64 `json:"base_doc_id"`
	NumDocs     uint32 `json:"num_docs"`
	TotalDocLen uint64 `json:"total_doc_len"`
}

type Manifest struct {
	Version     int               `json:"version"`
	NumDocs     uint64            `json:"num_docs"`
	TotalDocLen uint64            `json:"total_doc_len"`
	Segments    []ManifestSegment `json:"segments"`
}

type Builder struct {
	outputDir  string
	segmentMax int
	current    *index.Index
	manifest   Manifest
	closed     bool
}

func NewBuilder(
	outputDir string,
	segmentMax int,
) (*Builder, error) {

	if segmentMax <= 0 {
		return nil, fmt.Errorf("segment size must be positive")
	}

	absDir, err := filepath.Abs(outputDir)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(absDir, 0755); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, err
	}

	if len(entries) != 0 {
		return nil, fmt.Errorf(
			"output directory must be empty: %s",
			absDir,
		)
	}

	b := &Builder{
		outputDir:  absDir,
		segmentMax: segmentMax,
		current:    index.New(),
		manifest: Manifest{
			Version:  1,
			Segments: make([]ManifestSegment, 0),
		},
	}

	if err := b.writeManifest(b.manifest); err != nil {
		return nil, err
	}

	return b, nil
}

func (b *Builder) Add(p dataset.Passage) error {

	if b.closed {
		return fmt.Errorf("builder is closed")
	}

	b.current.AddDocument(p.PID, p.Text)

	if int(b.current.NumDocs) >= b.segmentMax {
		return b.flush()
	}

	return nil
}

func (b *Builder) flush() error {

	if b.current.NumDocs == 0 {
		return nil
	}

	sequence := len(b.manifest.Segments)

	name := fmt.Sprintf("segment_%06d", sequence)

	baseDocID := b.manifest.NumDocs

	segmentInfo := ManifestSegment{
		Name:        name,
		BaseDocID:   baseDocID,
		NumDocs:     b.current.NumDocs,
		TotalDocLen: b.current.TotalDocLen,
	}

	segmentDir := filepath.Join(b.outputDir, name)

	// Write the segment before publishing it in the manifest.
	if err := Write(segmentDir, b.current, baseDocID); err != nil {
		return err
	}

	// Create a new manifest state.
	next := b.manifest

	next.Segments = append(
		append([]ManifestSegment(nil), b.manifest.Segments...),
		segmentInfo,
	)

	next.NumDocs += uint64(segmentInfo.NumDocs)
	next.TotalDocLen += segmentInfo.TotalDocLen

	// Atomically replace the manifest.
	if err := b.writeManifest(next); err != nil {
		return err
	}

	b.manifest = next

	// Drop references to the old in-memory index.
	b.current = index.New()

	// Reclaim memory at segment boundaries.
	runtime.GC()

	return nil
}

func (b *Builder) writeManifest(m Manifest) error {

	tmp, err := os.CreateTemp(
		b.outputDir,
		".manifest-*.tmp",
	)

	if err != nil {
		return err
	}

	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(m); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(
		tmpPath,
		filepath.Join(b.outputDir, "manifest.json"),
	)
}

func (b *Builder) Stats() Manifest {
	result := b.manifest
	result.Segments = append(
		[]ManifestSegment(nil),
		b.manifest.Segments...,
	)
	return result
}

func (b *Builder) Close() error {

	if b.closed {
		return nil
	}

	if err := b.flush(); err != nil {
		return err
	}

	b.closed = true

	return nil
}
